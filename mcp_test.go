package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/mcp"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// mcpEnv is a real database, a real Atlas over it and the MCP server of
// the app, with an AI app connected in memory.
type mcpEnv struct {
	t   *testing.T
	dir string
	db  *store.Store
	a   *Atlas
	svc *mcp.Service
	cs  *sdk.ClientSession
}

func newMCPEnv(t *testing.T, tier mcp.Tier) *mcpEnv {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "atlas.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a := &Atlas{app: &app{dataDir: dir}}
	a.setStore(db)
	svc := mcp.NewService(mcpBackend{a}, "test", tier)
	e := &mcpEnv{t: t, dir: dir, db: db, a: a, svc: svc}
	e.cs = connect(t, svc, "claude-code")
	return e
}

func connect(t *testing.T, svc *mcp.Service, name string) *sdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	ct, st := sdk.NewInMemoryTransports()
	if _, err := svc.Server().Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := sdk.NewClient(&sdk.Implementation{Name: name, Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call calls a tool and decodes its structured result into out; it
// returns the error text when the tool failed.
func (e *mcpEnv) call(name string, args map[string]any, out any) string {
	e.t.Helper()
	return callTool(e.t, e.cs, name, args, out)
}

func callTool(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any, out any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		// A tool the tier does not list is unknown to the app.
		return err.Error()
	}
	if res.IsError {
		var texts []string
		for _, c := range res.Content {
			if tc, ok := c.(*sdk.TextContent); ok {
				texts = append(texts, tc.Text)
			}
		}
		return strings.Join(texts, "\n")
	}
	if out != nil {
		// Fields the result leaves out are zero, not what the last call left.
		reflect.ValueOf(out).Elem().SetZero()
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("%s: decoding %s: %v", name, b, err)
		}
	}
	return ""
}

// ok calls a tool that must succeed.
func (e *mcpEnv) ok(name string, args map[string]any, out any) {
	e.t.Helper()
	if msg := e.call(name, args, out); msg != "" {
		e.t.Fatalf("%s(%v): %s", name, args, msg)
	}
}

// fails calls a tool that must fail with a message holding want.
func (e *mcpEnv) fails(name string, args map[string]any, want string) string {
	e.t.Helper()
	msg := e.call(name, args, nil)
	if msg == "" || !strings.Contains(msg, want) {
		e.t.Fatalf("%s(%v) = %q, want an error with %q", name, args, msg, want)
	}
	return msg
}

func (e *mcpEnv) toolNames() []string {
	e.t.Helper()
	res, err := e.cs.ListTools(context.Background(), nil)
	if err != nil {
		e.t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
	}
	slices.Sort(names)
	return names
}

func mustDo[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

type itemV struct {
	ID            int64           `json:"id"`
	Where         string          `json:"where"`
	ProjectID     int64           `json:"projectId"`
	ParentID      int64           `json:"parentId"`
	Depth         int             `json:"depth"`
	Title         string          `json:"title"`
	Type          string          `json:"type"`
	Status        string          `json:"status"`
	StatusLabel   string          `json:"statusLabel"`
	Module        string          `json:"module"`
	Prerequisites []int64         `json:"prerequisites"`
	Due           bool            `json:"due"`
	UpdatedAt     int64           `json:"updatedAt"`
	AIChange      *store.AIChange `json:"aiChange"`
}

type projectV struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Stage      string `json:"stage"`
	StageLabel string `json:"stageLabel"`
	OrgName    string `json:"orgName"`
	UpdatedAt  int64  `json:"updatedAt"`
}

func TestMCPConnectGivesTheGuide(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	init := e.cs.InitializeResult()
	if !strings.Contains(init.Instructions, "进度由用户掌控") || !strings.Contains(init.Instructions, "get_context") {
		t.Fatalf("instructions = %q", init.Instructions)
	}
	res, err := e.cs.ListResources(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Resources) != 5 {
		t.Fatalf("resources = %d, want 5", len(res.Resources))
	}
	rr, err := e.cs.ReadResource(context.Background(), &sdk.ReadResourceParams{URI: "atlas://guide/philosophy"})
	if err != nil || !strings.Contains(rr.Contents[0].Text, "设计初衷") {
		t.Fatalf("philosophy = %+v, %v", rr, err)
	}
	var g struct{ Text string }
	e.ok("get_guide", map[string]any{"topic": "concepts"}, &g)
	if !strings.Contains(g.Text, "阶段 vs 状态") {
		t.Fatalf("concepts = %q", g.Text)
	}
	e.ok("get_guide", map[string]any{"topic": "all"}, &g)
	for _, part := range []string{"设计初衷", "概念", "写数据前要知道的规则", "推荐用法", "工具怎么用"} {
		if !strings.Contains(g.Text, part) {
			t.Fatalf("the whole guide lacks %q", part)
		}
	}
	// A topic not in the schema's list is refused before the tool runs.
	e.fails("get_guide", map[string]any{"topic": "nope"}, "does not equal any of")
}

// The guide names the statuses, types and stages as the store has them.
func TestMCPGuideMatchesTheStore(t *testing.T) {
	text, err := mcp.Guide("all")
	if err != nil {
		t.Fatal(err)
	}
	text += mcp.Instructions
	for _, v := range []string{
		string(store.StatusTodo), string(store.StatusScheduled), string(store.StatusDoing), string(store.StatusDone),
		string(store.TypeImprove), string(store.TypeBug), string(store.TypeFeature),
		string(store.StagePlanning), string(store.StageDeveloping), string(store.StageTesting),
		string(store.StageLive), string(store.StagePaused), string(store.StageFinished),
		"待办", "定时", "进行中", "完成", "改进", "新需求", "立项中", "开发中", "测试中", "上线中", "搁置中", "完结",
	} {
		if !strings.Contains(text, v) {
			t.Errorf("the guide does not name %q", v)
		}
	}
	// Every tool of the full tier is in the guide and has a description.
	e := newMCPEnv(t, mcp.TierFull)
	res, err := e.cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tl := range res.Tools {
		if !strings.Contains(text, "`"+tl.Name+"`") {
			t.Errorf("the guide does not name the tool %s", tl.Name)
		}
		if tl.Description == "" {
			t.Errorf("%s has no description", tl.Name)
		}
		schema, _ := json.Marshal(tl.InputSchema)
		var s struct {
			Properties map[string]struct {
				Description string `json:"description"`
			} `json:"properties"`
		}
		_ = json.Unmarshal(schema, &s)
		for name, p := range s.Properties {
			if p.Description == "" {
				t.Errorf("%s: %s has no description", tl.Name, name)
			}
		}
	}
}

func TestMCPTiers(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	read := []string{"get_context", "get_guide", "get_item", "get_project", "list_items", "list_projects", "search"}
	if got := e.toolNames(); !slices.Equal(got, read) {
		t.Fatalf("read tools = %v", got)
	}
	e.svc.SetTier(mcp.TierEdit)
	got := e.toolNames()
	if len(got) != 13 || slices.Contains(got, "set_item_status") || slices.Contains(got, "trash_items") || !slices.Contains(got, "create_items") {
		t.Fatalf("edit tools = %v", got)
	}
	e.svc.SetTier(mcp.TierFull)
	if got := e.toolNames(); len(got) != 15 {
		t.Fatalf("full tools = %v", got)
	}
	e.svc.SetTier(mcp.TierOff)
	if got := e.toolNames(); len(got) != 0 {
		t.Fatalf("off tools = %v", got)
	}
}

func TestMCPContext(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	p := mustDo[store.Project](t)
	game := p(e.db.AddProject(store.ProjectDraft{Name: "规则恐怖", FolderPath: filepath.Join(e.dir, "game")}, ""))
	nested := p(e.db.AddProject(store.ProjectDraft{Name: "关卡工具", FolderPath: filepath.Join(e.dir, "game", "tools")}, ""))
	work := mustDo[store.Org](t)(e.db.CreateOrg(store.OrgDraft{Name: "IndieArk"}))
	site := p(e.db.AddProject(store.ProjectDraft{Name: "官网", OrgID: work.ID}, ""))
	it := mustDo[store.Item](t)
	doing := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "切枪卡顿", Status: store.StatusDoing}))
	it(e.db.CreateItem(store.NewItem{ProjectID: site.ID, Title: "首页改版", Status: store.StatusDoing}))
	it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "还没开始"}))
	due := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "到点了", ScheduledAt: time.Now().Add(-time.Minute).UnixMilli()}))
	it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "还没到", ScheduledAt: time.Now().Add(time.Hour).UnixMilli()}))
	if err := e.a.SetCurrentProject(game.ID); err != nil {
		t.Fatal(err)
	}

	var out struct {
		Guide          string
		Tier           string
		Tools          []string
		CurrentOrg     struct{ Name string }
		Orgs           []struct{ Name string }
		MatchedProject *projectV
		OpenProject    *projectV
		Doing          []itemV
		Due            []itemV
	}
	// A folder inside the project's: the deepest project holding it.
	e.ok("get_context", map[string]any{"cwd": filepath.Join(e.dir, "GAME", "tools", "src")}, &out)
	if out.MatchedProject == nil || out.MatchedProject.ID != nested.ID {
		t.Fatalf("matched = %+v, want 关卡工具", out.MatchedProject)
	}
	e.ok("get_context", map[string]any{"cwd": filepath.Join(e.dir, "game") + string(filepath.Separator)}, &out)
	if out.MatchedProject == nil || out.MatchedProject.ID != game.ID || out.MatchedProject.StageLabel != "立项中" {
		t.Fatalf("matched = %+v, want 规则恐怖", out.MatchedProject)
	}
	if out.OpenProject == nil || out.OpenProject.ID != game.ID || out.CurrentOrg.Name != "个人" || len(out.Orgs) != 2 {
		t.Fatalf("open = %+v, org = %+v, orgs = %+v", out.OpenProject, out.CurrentOrg, out.Orgs)
	}
	if len(out.Doing) != 2 || out.Doing[0].Where == "" {
		t.Fatalf("doing = %+v", out.Doing)
	}
	var wheres []string
	for _, d := range out.Doing {
		wheres = append(wheres, d.Where)
	}
	if !slices.Contains(wheres, "IndieArk › 官网") || !slices.Contains(wheres, "个人 › 规则恐怖") {
		t.Fatalf("doing in %v", wheres)
	}
	if len(out.Due) != 1 || out.Due[0].ID != due.ID || !out.Due[0].Due {
		t.Fatalf("due = %+v", out.Due)
	}
	if out.Tier != "read" || len(out.Tools) != 7 || out.Guide == "" {
		t.Fatalf("tier = %s, tools = %v", out.Tier, out.Tools)
	}
	e.ok("get_context", map[string]any{"cwd": filepath.Join(e.dir, "elsewhere")}, &out)
	if out.MatchedProject != nil {
		t.Fatalf("matched elsewhere: %+v", out.MatchedProject)
	}
	_ = doing
}

func TestMCPReadTools(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	p := mustDo[store.Project](t)
	it := mustDo[store.Item](t)
	game := p(e.db.AddProject(store.ProjectDraft{Name: "规则恐怖", FolderPath: filepath.Join(e.dir, "game")}, ""))
	p(e.db.WriteProjectDescription(game.ID, "一个恐怖游戏", false, 0))
	weapons := mustDo[store.Module](t)(e.db.CreateModule(game.ID, "武器"))
	parent := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, ModuleID: weapons.ID, Title: "武器手感"}))
	child := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, ParentID: parent.ID, Type: store.TypeBug, Title: "切枪卡一帧",
		Note: "看图 ![](image:0123456789abcdef.png) 里的帧"}))
	later := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "换弹动画", Status: store.StatusDone}))
	if _, err := e.db.AddDep(child.ID, later.ID); err != nil {
		t.Fatal(err)
	}
	p(e.db.AddProject(store.ProjectDraft{Name: "完结的项目", Stage: store.StageFinished}, ""))

	var projects struct{ Projects []projectV }
	e.ok("list_projects", nil, &projects)
	var names []string
	for _, x := range projects.Projects {
		names = append(names, x.Name)
	}
	if !slices.Contains(names, "规则恐怖") || slices.Contains(names, "完结的项目") || !slices.Contains(names, "杂务") {
		t.Fatalf("projects = %v", names)
	}
	e.ok("list_projects", map[string]any{"stage": "finished"}, &projects)
	if len(projects.Projects) != 1 || projects.Projects[0].Name != "完结的项目" {
		t.Fatalf("finished = %+v", projects.Projects)
	}
	e.fails("list_projects", map[string]any{"stage": "nope"}, "does not equal any of")

	var proj struct {
		Project     projectV
		Description string
		Modules     []struct{ Name string }
		RecentDone  []itemV
	}
	for _, ref := range []string{"规则恐怖", strconv.FormatInt(game.ID, 10), filepath.Join(e.dir, "game", "src", "main.go")} {
		e.ok("get_project", map[string]any{"project": ref}, &proj)
		if proj.Project.ID != game.ID || proj.Description != "一个恐怖游戏" || len(proj.Modules) != 1 || len(proj.RecentDone) != 1 {
			t.Fatalf("get_project(%s) = %+v", ref, proj)
		}
	}
	e.fails("get_project", map[string]any{"project": "规则"}, "相近的项目：规则恐怖")
	e.ok("get_project", map[string]any{"project": "杂务"}, &proj)
	if proj.Project.Kind != "chores" || proj.Project.Stage != "" {
		t.Fatalf("chores = %+v", proj.Project)
	}

	var list struct {
		Items []itemV
		Total int
	}
	e.ok("list_items", map[string]any{"project": "规则恐怖"}, &list)
	if list.Total != 3 || list.Items[0].ID != parent.ID || list.Items[1].ID != child.ID || list.Items[1].Depth != 1 || list.Items[0].Module != "武器" {
		t.Fatalf("items = %+v", list.Items)
	}
	if list.Items[2].ID != later.ID || !slices.Equal(list.Items[2].Prerequisites, []int64{child.ID}) {
		t.Fatalf("later = %+v", list.Items[2])
	}
	e.ok("list_items", map[string]any{"project": "规则恐怖", "type": []string{"bug"}}, &list)
	if list.Total != 1 || list.Items[0].ID != child.ID {
		t.Fatalf("bugs = %+v", list.Items)
	}
	// Sub-items have modules of their own: this one has none.
	e.ok("list_items", map[string]any{"project": "规则恐怖", "module": "未分类"}, &list)
	if list.Total != 2 || list.Items[0].ID != child.ID || list.Items[1].ID != later.ID {
		t.Fatalf("no module = %+v", list.Items)
	}
	e.fails("list_items", map[string]any{"project": "规则恐怖", "module": "关卡"}, "现有的模块：武器")
	e.fails("list_items", map[string]any{"project": "规则恐怖", "status": []string{"busy"}}, "does not equal any of")

	var detail struct {
		Item      itemV
		Where     string
		Note      string
		Parent    *struct{ ID int64 }
		FollowUps []struct{ ID int64 }
	}
	e.ok("get_item", map[string]any{"id": child.ID}, &detail)
	wantPath := filepath.Join(e.dir, "images", "0123456789abcdef.png")
	if !strings.Contains(detail.Note, wantPath) || strings.Contains(detail.Note, "image:") {
		t.Fatalf("note = %q, want the path %s", detail.Note, wantPath)
	}
	if detail.Where != "个人 › 规则恐怖" || detail.Parent == nil || detail.Parent.ID != parent.ID || len(detail.FollowUps) != 1 {
		t.Fatalf("detail = %+v", detail)
	}
	e.fails("get_item", map[string]any{"id": 999}, "找不到")

	var found struct {
		Hits []struct {
			Item    itemV
			Snippet string
		}
	}
	e.ok("search", map[string]any{"query": "切枪"}, &found)
	if len(found.Hits) != 1 || found.Hits[0].Item.ID != child.ID || found.Hits[0].Item.Where != "个人 › 规则恐怖" {
		t.Fatalf("by title = %+v", found.Hits)
	}
	e.ok("search", map[string]any{"query": "里的帧"}, &found)
	if len(found.Hits) != 1 || found.Hits[0].Snippet == "" {
		t.Fatalf("by note = %+v", found.Hits)
	}
	// Reading writes nothing.
	if n, _ := e.db.AIChangeCount(0); n != 0 {
		t.Fatalf("reading recorded %d changes", n)
	}
}

func TestMCPCreateItems(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	var out struct{ Items []itemV }
	e.ok("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{
		{"title": "武器手感", "module": "武器", "createModule": true},
		{"title": "切枪卡一帧", "type": "bug", "parentInBatch": 1, "note": "复现：快速切枪"},
		{"title": "关卡二的门"},
	}}, &out)
	if len(out.Items) != 3 || out.Items[1].ParentID != out.Items[0].ID || out.Items[0].Module != "武器" || out.Items[1].Type != "bug" {
		t.Fatalf("created = %+v", out.Items)
	}
	for _, x := range out.Items {
		if x.Status != "todo" || x.AIChange == nil || x.AIChange.Client != "claude-code" {
			t.Fatalf("created = %+v", x)
		}
	}
	// The app shows them as the AI's.
	items := mustDo[[]store.Item](t)(e.db.Items(game.ID))
	for _, it := range items {
		if it.AIChange == nil || it.AIChange.Action != "create_items" {
			t.Fatalf("item %d AIChange = %+v", it.ID, it.AIChange)
		}
	}
	// This tier starts nothing.
	e.fails("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "开始它", "status": "doing"}}}, "permission_denied")
	// One bad item: none.
	e.fails("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "好的"}, {"title": "模块不存在", "module": "关卡"}}}, "第 2 条")
	if n := len(mustDo[[]store.Item](t)(e.db.Items(game.ID))); n != 3 {
		t.Fatalf("items after a failed batch = %d", n)
	}
	e.fails("create_items", map[string]any{"project": "不存在的项目", "items": []map[string]any{{"title": "x"}}}, "找不到项目")
	// The chores.
	e.ok("create_items", map[string]any{"project": "杂务", "items": []map[string]any{{"title": "装个软件"}}}, &out)
	if len(out.Items) != 1 || out.Items[0].ProjectID == game.ID {
		t.Fatalf("chores item = %+v", out.Items)
	}
}

func TestMCPUpdateItem(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	mustDo[store.Module](t)(e.db.CreateModule(game.ID, "武器"))
	it := mustDo[store.Item](t)(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "切枪", Note: "用户写的"}))

	var out struct{ Item itemV }
	e.ok("update_item", map[string]any{"id": it.ID, "note": "AI 补充", "title": "切枪卡一帧", "type": "bug", "module": "武器"}, &out)
	got := mustDo[store.Item](t)(e.db.Item(it.ID))
	if got.Note != "用户写的\n\nAI 补充" || got.Title != "切枪卡一帧" || got.Type != store.TypeBug || got.ModuleID == 0 {
		t.Fatalf("item = %+v", got)
	}
	if got.AIChange == nil || got.AIChange.Action != "update_item" || out.Item.UpdatedAt != got.UpdatedAt {
		t.Fatalf("AIChange = %+v, out = %+v", got.AIChange, out.Item)
	}
	// Replacing needs the time read; an old one is a conflict, with the
	// notes now.
	e.fails("update_item", map[string]any{"id": it.ID, "note": "x", "noteMode": "replace"}, "expectedUpdatedAt")
	msg := e.fails("update_item", map[string]any{"id": it.ID, "note": "x", "noteMode": "replace", "expectedUpdatedAt": it.UpdatedAt}, "version_conflict")
	if !strings.Contains(msg, "AI 补充") || !strings.Contains(msg, strconv.FormatInt(got.UpdatedAt, 10)) {
		t.Fatalf("conflict = %s", msg)
	}
	e.ok("update_item", map[string]any{"id": it.ID, "note": "重写", "noteMode": "replace", "expectedUpdatedAt": got.UpdatedAt}, &out)
	if n := mustDo[store.Item](t)(e.db.Item(it.ID)).Note; n != "重写" {
		t.Fatalf("note = %q", n)
	}
	// The user writes in the notes: the AI may not touch them, but may
	// the title.
	if err := e.a.SetEditing("note", it.ID, true); err != nil {
		t.Fatal(err)
	}
	e.fails("update_item", map[string]any{"id": it.ID, "note": "插一句"}, "user_editing")
	e.ok("update_item", map[string]any{"id": it.ID, "title": "切枪卡两帧"}, &out)
	if err := e.a.SetEditing("note", it.ID, false); err != nil {
		t.Fatal(err)
	}
	e.ok("update_item", map[string]any{"id": it.ID, "note": "插一句"}, &out)
	// Back to no module, and errors of the store pass on.
	e.ok("update_item", map[string]any{"id": it.ID, "module": ""}, &out)
	if out.Item.Module != "" {
		t.Fatalf("module = %q", out.Item.Module)
	}
	e.fails("update_item", map[string]any{"id": it.ID, "title": "  "}, "标题不能为空")
	e.fails("update_item", map[string]any{"id": it.ID}, "没有要改的内容")
	e.fails("update_item", map[string]any{"id": it.ID, "deeplink": "javascript:alert(1)"}, "链接")
	// The user changes it: no longer the AI's last change.
	mustDo[store.Item](t)(e.a.SetItemTitle(it.ID, "用户改的"))
	if c := mustDo[store.Item](t)(e.db.Item(it.ID)).AIChange; c != nil {
		t.Fatalf("after the user's change, AIChange = %+v", c)
	}
}

func TestMCPItemStatus(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	it := mustDo[store.Item](t)
	parent := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "武器手感"}))
	child := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, ParentID: parent.ID, Title: "切枪", Status: store.StatusDoing}))

	// Not a tool of this tier.
	e.fails("set_item_status", map[string]any{"ids": []int64{parent.ID}, "status": "done"}, "unknown tool")
	e.svc.SetTier(mcp.TierFull)

	var out struct {
		Items  []itemV
		Failed []struct{ ID int64 }
	}
	e.ok("set_item_status", map[string]any{"ids": []int64{parent.ID}, "status": "done"}, &out)
	if c := mustDo[store.Item](t)(e.db.Item(child.ID)); c.Status != store.StatusDone {
		t.Fatalf("child = %s, want carried to done", c.Status)
	}
	e.ok("set_item_status", map[string]any{"ids": []int64{parent.ID}, "status": "reopen"}, &out)
	if c := mustDo[store.Item](t)(e.db.Item(child.ID)); c.Status != store.StatusDoing {
		t.Fatalf("child = %s, want back to doing", c.Status)
	}
	e.fails("set_item_status", map[string]any{"ids": []int64{parent.ID}, "status": "scheduled"}, "scheduledAt")
	at := time.Now().Add(time.Hour).Truncate(time.Second)
	e.ok("set_item_status", map[string]any{"ids": []int64{parent.ID}, "status": "scheduled", "scheduledAt": at.Format(time.RFC3339)}, &out)
	if p := mustDo[store.Item](t)(e.db.Item(parent.ID)); p.Status != store.StatusScheduled || p.ScheduledAt != at.UnixMilli() {
		t.Fatalf("parent = %s at %d", p.Status, p.ScheduledAt)
	}
	// One of two missing: the other still changes.
	e.ok("set_item_status", map[string]any{"ids": []int64{parent.ID, 999}, "status": "doing"}, &out)
	if len(out.Items) != 1 || len(out.Failed) != 1 || out.Failed[0].ID != 999 || out.Items[0].Status != "doing" {
		t.Fatalf("out = %+v", out)
	}
	e.fails("set_item_status", map[string]any{"ids": []int64{999}, "status": "doing"}, "找不到")
	e.fails("set_item_status", map[string]any{"ids": []int64{parent.ID}, "status": "busy"}, "does not equal any of")
	if c := mustDo[store.Item](t)(e.db.Item(parent.ID)).AIChange; c == nil || c.Action != "set_item_status" {
		t.Fatalf("AIChange = %+v", c)
	}
}

func TestMCPProjects(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	var out struct {
		Project     projectV
		Description string
	}
	e.ok("update_project", map[string]any{"project": "规则恐怖", "description": "第一段"}, &out)
	e.ok("update_project", map[string]any{"project": "规则恐怖", "description": "第二段"}, &out)
	if out.Description != "第一段\n\n第二段" {
		t.Fatalf("description = %q", out.Description)
	}
	e.fails("update_project", map[string]any{"project": "规则恐怖", "stage": "testing"}, "permission_denied")
	if err := e.a.SetEditing("description", game.ID, true); err != nil {
		t.Fatal(err)
	}
	e.fails("update_project", map[string]any{"project": "规则恐怖", "description": "x"}, "user_editing")
	if err := e.a.SetEditing("description", game.ID, false); err != nil {
		t.Fatal(err)
	}
	e.fails("update_project", map[string]any{"project": "规则恐怖", "description": "x", "descriptionMode": "replace", "expectedUpdatedAt": 1}, "version_conflict")

	e.svc.SetTier(mcp.TierFull)
	e.ok("update_project", map[string]any{"project": "规则恐怖", "stage": "testing"}, &out)
	p := mustDo[store.Project](t)(e.db.Project(game.ID))
	if p.Stage != store.StageTesting || p.AIChange == nil || p.AIChange.Action != "update_project" {
		t.Fatalf("project = %+v", p)
	}
	if h := mustDo[[]store.StageStep](t)(e.db.StageHistory(game.ID)); len(h) != 2 {
		t.Fatalf("stage history = %+v", h)
	}
	e.fails("update_project", map[string]any{"project": "杂务", "stage": "live"}, "杂务")
	e.fails("update_project", map[string]any{"project": "规则恐怖", "stage": "done"}, "does not equal any of")

	var mod struct {
		ID      int64
		Existed bool
	}
	e.ok("create_module", map[string]any{"project": "规则恐怖", "name": "武器"}, &mod)
	first := mod.ID
	e.ok("create_module", map[string]any{"project": "规则恐怖", "name": "武器"}, &mod)
	if !mod.Existed || mod.ID != first {
		t.Fatalf("second create_module = %+v", mod)
	}
}

func TestMCPLinkMoveTrash(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	other := mustDo[store.Project](t)(e.db.CreateProject("关卡工具"))
	it := mustDo[store.Item](t)
	a := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "A"}))
	b := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "B"}))
	c := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "C"}))

	e.ok("link_items", map[string]any{"before": a.ID, "after": b.ID}, nil)
	e.fails("link_items", map[string]any{"before": b.ID, "after": a.ID}, "")
	if deps := mustDo[[]store.Dep](t)(e.db.Deps(game.ID)); len(deps) != 1 {
		t.Fatalf("deps = %+v", deps)
	}
	e.ok("link_items", map[string]any{"before": a.ID, "after": b.ID, "remove": true}, nil)
	if deps := mustDo[[]store.Dep](t)(e.db.Deps(game.ID)); len(deps) != 0 {
		t.Fatalf("deps after remove = %+v", deps)
	}

	// After an anchor, in the order given.
	e.ok("move_items", map[string]any{"ids": []int64{a.ID, b.ID}, "anchor": c.ID, "place": "after"}, nil)
	var titles []string
	for _, x := range mustDo[[]store.Item](t)(e.db.Items(game.ID)) {
		titles = append(titles, x.Title)
	}
	if strings.Join(titles, "") != "CAB" {
		t.Fatalf("order = %v", titles)
	}
	e.ok("move_items", map[string]any{"ids": []int64{b.ID}, "anchor": a.ID, "place": "inside"}, nil)
	if x := mustDo[store.Item](t)(e.db.Item(b.ID)); x.ParentID != a.ID {
		t.Fatalf("b's parent = %d", x.ParentID)
	}
	e.ok("move_items", map[string]any{"ids": []int64{a.ID}, "project": "关卡工具"}, nil)
	if x := mustDo[store.Item](t)(e.db.Item(b.ID)); x.ProjectID != other.ID {
		t.Fatalf("b went to %d, want along with a", x.ProjectID)
	}
	e.fails("move_items", map[string]any{"ids": []int64{c.ID}}, "选一个")

	e.fails("trash_items", map[string]any{"ids": []int64{c.ID}}, "unknown tool")
	e.svc.SetTier(mcp.TierFull)
	var tr struct {
		Batch   int64
		Trashed int
	}
	e.ok("trash_items", map[string]any{"ids": []int64{c.ID}}, &tr)
	if tr.Trashed != 1 || tr.Batch == 0 {
		t.Fatalf("trash = %+v", tr)
	}
	if n := mustDo[int](t)(e.db.TrashCount()); n != 1 {
		t.Fatalf("trash count = %d", n)
	}
	// The user can take it back.
	if _, err := e.a.RestoreBatch(tr.Batch); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Item(c.ID); err != nil {
		t.Fatalf("restored: %v", err)
	}
}

// The HTTP endpoint answers only with the token, from this machine.
func TestMCPHTTP(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	h := mcp.NewHost(e.svc, e.dir, "test")
	token := mcp.NewToken()
	port, err := h.Start(token)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	info, err := mcp.ReadInfo(e.dir)
	if err != nil || !info.Enabled || info.Port != port || info.Token != token || info.PID != os.Getpid() {
		t.Fatalf("info = %+v, %v", info, err)
	}
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	get := func(path string, header map[string]string) int {
		req, _ := http.NewRequest(http.MethodGet, base+path, nil)
		for k, v := range header {
			if k == "Host" {
				req.Host = v
			} else {
				req.Header.Set(k, v)
			}
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res.StatusCode
	}
	if code := get("/health", nil); code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", code)
	}
	if code := get("/health", map[string]string{"Authorization": "Bearer wrong"}); code != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", code)
	}
	if code := get("/health", map[string]string{"Authorization": "Bearer " + token}); code != http.StatusOK {
		t.Fatalf("token: %d", code)
	}
	// DNS rebinding: a page of another name reaching 127.0.0.1.
	req, _ := http.NewRequest(http.MethodPost, base+"/mcp", strings.NewReader(`{}`))
	req.Host = "evil.example"
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("other host: %d", res.StatusCode)
	}

	// A real client with the token.
	client := &http.Client{Transport: headerRT{"Bearer " + token}}
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "codex", Version: "1"}, nil).Connect(context.Background(),
		&sdk.StreamableClientTransport{Endpoint: info.URL(), HTTPClient: client}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ Tier string }
	if msg := callTool(t, cs, "get_context", nil, &out); msg != "" || out.Tier != "read" {
		t.Fatalf("get_context = %q, %+v", msg, out)
	}
	if cl := e.svc.Clients(); !slices.ContainsFunc(cl, func(c mcp.Client) bool { return c.Name == "codex" }) {
		t.Fatalf("clients = %+v", cl)
	}
	cs.Close()

	h.Stop()
	if info, _ := mcp.ReadInfo(e.dir); info.Enabled || info.Port != 0 {
		t.Fatalf("stopped info = %+v", info)
	}
	if _, err := http.Get(base + "/health"); err == nil {
		t.Fatal("still serving after Stop")
	}
	h.Close()
	if _, err := os.Stat(filepath.Join(e.dir, mcp.InfoFile)); !os.IsNotExist(err) {
		t.Fatalf("info file after Close: %v", err)
	}
}

type headerRT struct{ auth string }

func (h headerRT) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", h.auth)
	return http.DefaultTransport.RoundTrip(r)
}

// The bridge passes an AI app on stdio through to the running app, and
// says why when it cannot.
func TestMCPBridge(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	h := mcp.NewHost(e.svc, e.dir, "test")
	if _, err := h.Start(mcp.NewToken()); err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	bridged := func(want string) (*sdk.ClientSession, func()) {
		ctx, cancel := context.WithCancel(context.Background())
		ct, st := sdk.NewInMemoryTransports()
		done := make(chan struct{})
		go func() {
			(&mcp.Bridge{DataDir: e.dir, Stdio: st}).Run(ctx)
			close(done)
		}()
		cs, err := sdk.NewClient(&sdk.Implementation{Name: "claude-code", Version: "1"}, nil).Connect(ctx, ct, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(cs.InitializeResult().Instructions, want) {
			t.Fatalf("instructions = %q, want %q", cs.InitializeResult().Instructions, want)
		}
		return cs, func() {
			cs.Close()
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the bridge did not end")
			}
		}
	}

	cs, end := bridged("进度由用户掌控")
	var out struct{ Tier string }
	if msg := callTool(t, cs, "get_context", nil, &out); msg != "" || out.Tier != "read" {
		t.Fatalf("through the bridge: %q, %+v", msg, out)
	}
	var list struct{ Projects []projectV }
	if msg := callTool(t, cs, "list_projects", nil, &list); msg != "" || len(list.Projects) != 2 {
		t.Fatalf("list_projects through the bridge: %q, %+v", msg, list)
	}
	end()

	// MCP off in the running app: a stand-in with the same instructions
	// and tools says so.
	h.Stop()
	cs, end = bridged("进度由用户掌控")
	if msg := callTool(t, cs, "get_context", nil, nil); !strings.Contains(msg, "设置 → AI 接入") {
		t.Fatalf("stand-in = %q", msg)
	}
	end()
}
