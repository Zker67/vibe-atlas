package main

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/mcp"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// promptIDs are the items a prompt lists, by the #id of each line, and
// whether each is starred.
func promptIDs(t *testing.T, cs *sdk.ClientSession, name string, args map[string]string) ([]int64, map[int64]bool) {
	t.Helper()
	res, err := cs.GetPrompt(context.Background(), &sdk.GetPromptParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Messages[0].Content.(*sdk.TextContent).Text
	_, list, _ := strings.Cut(text, "没被挡住的待办")
	list, _, _ = strings.Cut(list, "请这样做")
	var ids []int64
	star := map[int64]bool{}
	for _, m := range regexp.MustCompile(`(?m)^- #(\d+) .*$`).FindAllStringSubmatch(list, -1) {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		ids = append(ids, id)
		star[id] = strings.HasSuffix(m[0], "★")
	}
	return ids, star
}

type lineV struct {
	ID    int64 `json:"id"`
	Depth int   `json:"depth"`
	Ready bool  `json:"ready"`
}

// 可以开始 keeps its meaning; what can be done now is unblocked, the same
// in get_project and start_next.
func TestMCPUnblocked(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	it := mustDo[store.Item](t)
	plain := mustDo[store.Project](t)(e.db.CreateProject("只有待办"))
	var todo []int64
	for _, title := range []string{"一", "二", "三"} {
		todo = append(todo, it(e.db.CreateItem(store.NewItem{ProjectID: plain.ID, Title: title})).ID)
	}
	var proj struct {
		Ready          []lineV
		Unblocked      []lineV
		UnblockedTotal int
	}
	e.ok("get_project", map[string]any{"project": "只有待办"}, &proj)
	ids, _ := promptIDs(t, e.cs, "start_next", map[string]string{"project": "只有待办"})
	var free []int64
	for _, x := range proj.Unblocked {
		free = append(free, x.ID)
	}
	if len(proj.Ready) != 0 || !slices.Equal(free, todo) || proj.UnblockedTotal != 3 || !slices.Equal(ids, todo) {
		t.Fatalf("ready %v, unblocked %v, start_next %v; want %v", proj.Ready, free, ids, todo)
	}

	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	first := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "先做的"}))
	waits := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "等先做的"}))
	held := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "还被挡着"}))
	blocker := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "挡着别人的"}))
	for _, d := range [][2]int64{{first.ID, waits.ID}, {blocker.ID, held.ID}} {
		if _, err := e.db.AddDep(d[0], d[1]); err != nil {
			t.Fatal(err)
		}
	}
	it(e.db.SetItemStatus(first.ID, store.StatusDone))
	e.ok("get_project", map[string]any{"project": "规则恐怖"}, &proj)
	if len(proj.Ready) != 1 || proj.Ready[0].ID != waits.ID {
		t.Fatalf("ready = %+v", proj.Ready)
	}
	got := map[int64]bool{}
	for _, x := range proj.Unblocked {
		got[x.ID] = x.Ready
	}
	if ready, ok := got[waits.ID]; !ok || !ready || len(got) != 2 || got[blocker.ID] {
		t.Fatalf("unblocked = %+v", proj.Unblocked)
	}
	ids, star := promptIDs(t, e.cs, "start_next", map[string]string{"project": "规则恐怖"})
	if len(ids) != 2 || ids[0] != waits.ID || !star[waits.ID] || star[blocker.ID] {
		t.Fatalf("start_next = %v %v", ids, star)
	}
}

// fillProject makes n items in a project as a user's: Chinese titles of 15
// to 30 characters, modules, sub-items three deep, some prerequisites,
// notes and times.
func fillProject(t *testing.T, db *store.Store, projectID int64, n int) {
	t.Helper()
	var modules []int64
	for _, name := range []string{"武器系统", "关卡", "UI", "存档"} {
		modules = append(modules, mustDo[store.Module](t)(db.CreateModule(projectID, name)).ID)
	}
	words := []rune("切枪卡顿换弹动画关卡二的门打不开存档读取失败界面字体太小敌人寻路卡墙音效延迟背包排序错误任务提示不清楚")
	var ids []int64
	for i := range n {
		size := 15 + i%16
		title := make([]rune, size)
		for j := range title {
			title[j] = words[(i*7+j*3)%len(words)]
		}
		in := store.NewItem{ProjectID: projectID, Title: string(title), ModuleID: modules[i%len(modules)], Type: []store.ItemType{store.TypeImprove, store.TypeBug, store.TypeFeature}[i%3]}
		if i%4 != 0 && len(ids) > 0 {
			in.ParentID = ids[len(ids)-1] // chains of sub-items, three deep
			if i%4 == 3 {
				in.ParentID = 0
			}
		}
		if i%5 == 0 {
			in.Note = "复现步骤：快速切换武器两次。"
			in.Deeplink = "https://example.com/issue/" + strconv.Itoa(i)
		}
		switch i % 10 {
		case 1:
			in.Status = store.StatusDoing
		case 2:
			in.Status = store.StatusDone
		case 3:
			in.ScheduledAt = time.Now().Add(time.Duration(i) * time.Hour).UnixMilli()
		}
		ids = append(ids, mustDo[store.Item](t)(db.CreateItem(in)).ID)
	}
	for i := 10; i < len(ids); i += 9 {
		_, _ = db.AddDep(ids[i-10], ids[i]) // some fail as sub-items of one another: fine
	}
}

// resultBytes is the size of what a tool gives: the structured result, and
// all of the result as sent (the text holds the same JSON again).
func resultBytes(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) (int, int) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("%s: %v %+v", name, err, res)
	}
	structured, _ := json.Marshal(res.StructuredContent)
	all, _ := json.Marshal(res)
	return len(structured), len(all)
}

// maxPageBytes is the most a default page of list_items may weigh.
const maxPageBytes = 24 * 1024

func TestMCPListSize(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	fillProject(t, e.db, game.ID, 200)
	if err := e.a.SetCurrentProject(game.ID); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name string
		args map[string]any
	}{
		{"get_context", nil},
		{"get_project", map[string]any{"project": "规则恐怖"}},
		{"list_items", map[string]any{"project": "规则恐怖"}},
		{"list_items", map[string]any{"project": "规则恐怖", "limit": 200}},
		{"search", map[string]any{"query": "卡"}},
		{"get_guide", nil},
		{"get_guide", map[string]any{"topic": "all"}},
	} {
		s, all := resultBytes(t, e.cs, c.name, c.args)
		a, _ := json.Marshal(c.args)
		t.Logf("%-12s %-44s structured %6d B, whole result %6d B", c.name, a, s, all)
		if c.name == "list_items" && c.args["limit"] == nil && s > maxPageBytes {
			t.Errorf("a default page of list_items weighs %d B, more than %d", s, maxPageBytes)
		}
	}

	// The pages, in turn, are the queue in order.
	var page struct {
		Items      []lineV
		Total      int
		NextCursor string
	}
	var paged []int64
	args := map[string]any{"project": "规则恐怖"}
	for {
		e.ok("list_items", args, &page)
		if len(page.Items) > 80 {
			t.Fatalf("a page of %d", len(page.Items))
		}
		for _, x := range page.Items {
			paged = append(paged, x.ID)
		}
		if page.NextCursor == "" {
			break
		}
		args["cursor"] = page.NextCursor
	}
	e.ok("list_items", map[string]any{"project": "规则恐怖", "limit": 200}, &page)
	var whole []int64
	for _, x := range page.Items {
		whole = append(whole, x.ID)
	}
	if page.Total != 200 || page.NextCursor != "" || !slices.Equal(paged, whole) {
		t.Fatalf("paged %d, whole %d of %d, next %q", len(paged), len(whole), page.Total, page.NextCursor)
	}
	e.fails("list_items", map[string]any{"project": "规则恐怖", "limit": 201}, "limit")

	// get_project and get_context cap their lists and say how many there are.
	var proj struct {
		Doing      []lineV
		DoingTotal int
	}
	e.ok("get_project", map[string]any{"project": "规则恐怖"}, &proj)
	if proj.DoingTotal != 20 || len(proj.Doing) != 20 {
		t.Fatalf("doing %d of %d", len(proj.Doing), proj.DoingTotal)
	}
	fillProject(t, e.db, mustDo[store.Project](t)(e.db.CreateProject("关卡工具")).ID, 400)
	var ctx struct {
		Doing      []lineV
		DoingTotal int
	}
	e.ok("get_context", nil, &ctx)
	if ctx.DoingTotal != 60 || len(ctx.Doing) != 50 {
		t.Fatalf("context doing %d of %d", len(ctx.Doing), ctx.DoingTotal)
	}
}

func TestMCPGuideIndex(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	var g struct{ Text string }
	e.ok("get_guide", nil, &g)
	for _, topic := range []string{"philosophy", "concepts", "rules", "workflow", "tools", "all"} {
		if !strings.Contains(g.Text, topic) {
			t.Fatalf("the index lacks %s: %q", topic, g.Text)
		}
	}
	if strings.Contains(g.Text, "## 核心理念") {
		t.Fatal("the index holds the guide itself")
	}
	whole, err := mcp.Guide("all")
	if err != nil {
		t.Fatal(err)
	}
	e.ok("get_guide", map[string]any{"topic": "all"}, &g)
	if g.Text != whole {
		t.Fatal("topic all is not the whole guide")
	}
	// Not asked to read it all every time.
	if strings.Contains(mcp.Instructions, "第一次使用时调用 get_guide") {
		t.Fatal("the instructions still ask for the whole guide")
	}
}

// The parameters that take one of a few values list them in the schema,
// from the store's constants.
func TestMCPEnums(t *testing.T) {
	e := newMCPEnv(t, mcp.TierFull)
	res, err := e.cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]map[string]any{}
	for _, tl := range res.Tools {
		b, _ := json.Marshal(tl.InputSchema)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		schemas[tl.Name] = m
	}
	at := func(tool string, path ...string) []string {
		var node any = schemas[tool]
		for _, p := range path {
			node = node.(map[string]any)[p]
		}
		var out []string
		for _, v := range node.(map[string]any)["enum"].([]any) {
			if v == nil {
				out = append(out, "null")
			} else {
				out = append(out, v.(string))
			}
		}
		return out
	}
	statuses := []string{string(store.StatusTodo), string(store.StatusScheduled), string(store.StatusDoing), string(store.StatusDone)}
	types := []string{string(store.TypeImprove), string(store.TypeBug), string(store.TypeFeature)}
	stages := []string{string(store.StagePlanning), string(store.StageDeveloping), string(store.StageTesting),
		string(store.StageLive), string(store.StagePaused), string(store.StageFinished)}
	for _, c := range []struct {
		tool string
		path []string
		want []string
	}{
		{"list_projects", []string{"properties", "stage"}, stages},
		{"list_items", []string{"properties", "status", "items"}, statuses},
		{"list_items", []string{"properties", "type", "items"}, types},
		{"create_items", []string{"properties", "items", "items", "properties", "type"}, types},
		{"create_items", []string{"properties", "items", "items", "properties", "status"}, statuses},
		{"update_item", []string{"properties", "type"}, append(slices.Clone(types), "null")},
		{"update_item", []string{"properties", "noteMode"}, []string{"append", "replace"}},
		{"set_item_status", []string{"properties", "status"}, append(slices.Clone(statuses), "reopen")},
		{"update_project", []string{"properties", "stage"}, stages},
		{"update_project", []string{"properties", "descriptionMode"}, []string{"append", "replace"}},
		{"move_items", []string{"properties", "place"}, []string{string(store.PlaceBefore), string(store.PlaceAfter), string(store.PlaceInside)}},
		{"get_guide", []string{"properties", "topic"}, []string{"philosophy", "concepts", "rules", "workflow", "tools", "all"}},
	} {
		if got := at(c.tool, c.path...); !slices.Equal(got, c.want) {
			t.Errorf("%s %v = %v, want %v", c.tool, c.path, got, c.want)
		}
	}
	// A value not listed is refused before the tool runs, naming those that
	// are; leaving an optional one out is fine.
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	it := mustDo[store.Item](t)(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "切枪"}))
	msg := e.fails("update_item", map[string]any{"id": it.ID, "type": "task"}, "does not equal any of")
	if !strings.Contains(msg, "improve") {
		t.Fatalf("refusal = %q", msg)
	}
	e.ok("update_item", map[string]any{"id": it.ID, "title": "切枪卡顿"}, nil)
	e.fails("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "x", "type": "task"}}}, "does not equal any of")
	if n := e.records(); n != 1 {
		t.Fatalf("records = %d", n)
	}
}
