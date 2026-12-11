package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/mcp"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// lastChange is the last change AI apps made, as 改动记录 lists it.
func (e *mcpEnv) lastChange() store.AIChangeEntry {
	e.t.Helper()
	list := mustDo[[]store.AIChangeEntry](e.t)(e.a.AIChanges(store.AIChangeFilter{Limit: 1}))
	if len(list) == 0 {
		e.t.Fatal("no AI change recorded")
	}
	return list[0]
}

// undo undoes a change, which must go through without conflict.
func (e *mcpEnv) undo(id int64) {
	e.t.Helper()
	res := mustDo[store.UndoResult](e.t)(e.a.UndoAIChange(id, false))
	if len(res.Undone) != 1 || len(res.Conflicts) != 0 || len(res.Skipped) != 0 {
		e.t.Fatalf("undo %d = %+v", id, res)
	}
}

func titlesOf(t *testing.T, db *store.Store, projectID int64) string {
	t.Helper()
	// In the user's order, whatever their status.
	items := mustDo[[]store.Item](t)(db.Items(projectID))
	slices.SortFunc(items, func(a, b store.Item) int { return int(a.SortOrder - b.SortOrder) })
	var titles []string
	for _, x := range items {
		if x.ParentID == 0 {
			titles = append(titles, x.Title)
		}
	}
	return strings.Join(titles, "")
}

func TestMCPUndoEachTool(t *testing.T) {
	e := newMCPEnv(t, mcp.TierFull)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	other := mustDo[store.Project](t)(e.db.CreateProject("关卡工具"))
	it := mustDo[store.Item](t)
	a := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "A", Note: "原备注"}))
	b := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "B"}))
	c := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "C"}))

	// update_item: the fields and the time go back, the mark goes.
	e.ok("update_item", map[string]any{"id": a.ID, "note": "AI 补充", "title": "A2"}, nil)
	ch := e.lastChange()
	if ch.Text != "改了「A2」的标题、备注" || ch.Client != "claude-code" || ch.Session == "" || ch.ProjectName != "规则恐怖" {
		t.Fatalf("entry = %+v", ch)
	}
	e.undo(ch.ID)
	got := it(e.db.Item(a.ID))
	if got.Title != "A" || got.Note != "原备注" || got.UpdatedAt != a.UpdatedAt || got.AIChange != nil {
		t.Fatalf("after undoing update_item: %+v", got)
	}
	if ch = e.lastChange(); ch.UndoneAt == 0 {
		t.Fatalf("not marked undone: %+v", ch)
	}

	// set_item_status: the status and its times go back, with the items
	// its completion carried.
	child := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, ParentID: b.ID, Title: "B1"}))
	started := it(e.db.SetItemStatus(b.ID, store.StatusDoing))
	e.ok("set_item_status", map[string]any{"ids": []int64{b.ID}, "status": "done"}, nil)
	if x := it(e.db.Item(child.ID)); x.Status != store.StatusDone {
		t.Fatalf("child not carried: %s", x.Status)
	}
	ch = e.lastChange()
	if ch.Text != "把「B」标为完成" {
		t.Fatalf("text = %q", ch.Text)
	}
	e.undo(ch.ID)
	got = it(e.db.Item(b.ID))
	if got.Status != store.StatusDoing || got.StartedAt != started.StartedAt || got.DoneAt != 0 {
		t.Fatalf("after undoing done: %+v", got)
	}
	if x := it(e.db.Item(child.ID)); x.Status != store.StatusTodo {
		t.Fatalf("child after undo: %s", x.Status)
	}

	// move_items within the project: back between its neighbours.
	e.ok("move_items", map[string]any{"ids": []int64{a.ID}, "anchor": c.ID, "place": "after"}, nil)
	if got := titlesOf(t, e.db, game.ID); got != "BCA" {
		t.Fatalf("moved = %s", got)
	}
	e.undo(e.lastChange().ID)
	if got := titlesOf(t, e.db, game.ID); got != "ABC" {
		t.Fatalf("after undoing the move = %s", got)
	}
	// To another project, and back with its module.
	ui := mustDo[store.Module](t)(e.db.CreateModule(game.ID, "UI"))
	it(e.db.SetItemModule(b.ID, ui.ID))
	e.ok("move_items", map[string]any{"ids": []int64{b.ID}, "project": "关卡工具"}, nil)
	ch = e.lastChange()
	if ch.Text != "把「B」移到「关卡工具」" {
		t.Fatalf("text = %q", ch.Text)
	}
	e.undo(ch.ID)
	got = it(e.db.Item(b.ID))
	if got.ProjectID != game.ID || got.ModuleID != ui.ID || titlesOf(t, e.db, game.ID) != "ABC" || titlesOf(t, e.db, other.ID) != "" {
		t.Fatalf("after undoing the move to another project: %+v, %s", got, titlesOf(t, e.db, game.ID))
	}

	// create_items: what it made goes to the trash.
	var made struct{ Items []itemV }
	e.ok("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "AI 记的"}}}, &made)
	trashed := mustDo[int](t)(e.db.TrashCount())
	ch = e.lastChange()
	if ch.Text != "新建「AI 记的」" {
		t.Fatalf("text = %q", ch.Text)
	}
	e.undo(ch.ID)
	if _, err := e.db.Item(made.Items[0].ID); err == nil || mustDo[int](t)(e.db.TrashCount()) != trashed+1 {
		t.Fatal("the item made is not in the trash")
	}

	// trash_items: what it trashed comes back.
	e.ok("trash_items", map[string]any{"ids": []int64{c.ID}}, nil)
	ch = e.lastChange()
	if ch.Text != "把「C」移进回收站" || !ch.Gone {
		t.Fatalf("entry = %+v", ch)
	}
	e.undo(ch.ID)
	if _, err := e.db.Item(c.ID); err != nil {
		t.Fatalf("not restored: %v", err)
	}

	// update_project: the description, stage and its history go back.
	steps := len(mustDo[[]store.StageStep](t)(e.db.StageHistory(game.ID)))
	e.ok("update_project", map[string]any{"project": "规则恐怖", "description": "AI 写的说明", "stage": "testing"}, nil)
	ch = e.lastChange()
	if ch.Text != "改了「规则恐怖」的项目说明，把「规则恐怖」的阶段改为测试中" {
		t.Fatalf("text = %q", ch.Text)
	}
	e.undo(ch.ID)
	p := mustDo[store.Project](t)(e.db.Project(game.ID))
	if p.Description != "" || p.Stage != game.Stage || p.StageAt != game.StageAt || p.AIChange != nil ||
		len(mustDo[[]store.StageStep](t)(e.db.StageHistory(game.ID))) != steps {
		t.Fatalf("after undoing update_project: %+v", p)
	}

	// create_module: deleted while empty; kept once the user filled it.
	var mod struct{ ID int64 }
	e.ok("create_module", map[string]any{"project": "规则恐怖", "name": "武器系统"}, &mod)
	e.undo(e.lastChange().ID)
	if _, err := e.db.Modules(game.ID); err != nil {
		t.Fatal(err)
	}
	for _, m := range mustDo[[]store.Module](t)(e.db.Modules(game.ID)) {
		if m.ID == mod.ID {
			t.Fatal("the module made is still there")
		}
	}
	e.ok("create_module", map[string]any{"project": "规则恐怖", "name": "音频"}, &mod)
	id := e.lastChange().ID
	it(e.db.SetItemModule(c.ID, mod.ID))
	res := mustDo[store.UndoResult](t)(e.a.UndoAIChange(id, true))
	if len(res.Undone) != 0 || len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0].Reason, "已经有改进点") {
		t.Fatalf("undoing a module in use = %+v", res)
	}

	// link_items: the prerequisite goes.
	e.ok("link_items", map[string]any{"before": a.ID, "after": c.ID}, nil)
	ch = e.lastChange()
	if ch.Text != "把「A」设为「C」的前置" {
		t.Fatalf("text = %q", ch.Text)
	}
	e.undo(ch.ID)
	if deps := mustDo[[]store.Dep](t)(e.db.Deps(game.ID)); len(deps) != 0 {
		t.Fatalf("deps after undo = %+v", deps)
	}

	// Filters: by project (a move counts for the project moved to), by item.
	if list := mustDo[[]store.AIChangeEntry](t)(e.a.AIChanges(store.AIChangeFilter{ProjectID: other.ID})); len(list) != 1 || list[0].Action != "move_items" {
		t.Fatalf("changes of the other project = %+v", list)
	}
	if list := mustDo[[]store.AIChangeEntry](t)(e.a.AIChanges(store.AIChangeFilter{Target: "item", TargetID: b.ID})); len(list) != 2 {
		t.Fatalf("changes of B = %d", len(list))
	}
}

func TestMCPUndoSession(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	x := mustDo[store.Item](t)(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "切枪卡顿"}))
	other := connect(t, e.svc, "codex")

	e.ok("update_item", map[string]any{"id": x.ID, "note": "第一次"}, nil)
	e.ok("update_item", map[string]any{"id": x.ID, "type": "bug"}, nil)
	e.ok("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "新的"}}}, nil)
	if msg := callTool(t, other, "create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "别的对话记的"}}}, nil); msg != "" {
		t.Fatal(msg)
	}
	list := mustDo[[]store.AIChangeEntry](t)(e.a.AIChanges(store.AIChangeFilter{}))
	if len(list) != 4 || list[0].Client != "codex" || list[0].Session == list[1].Session {
		t.Fatalf("changes = %+v", list)
	}
	session := list[1].Session

	// The user changed the item since: the whole session waits for a decision.
	mustDo[store.Item](t)(e.a.SetItemTitle(x.ID, "切枪卡一帧"))
	res := mustDo[store.UndoResult](t)(e.a.UndoAISession(session, false))
	if len(res.Conflicts) == 0 || len(res.Undone) != 0 {
		t.Fatalf("undo session with a conflict = %+v", res)
	}
	if n := len(mustDo[[]store.Item](t)(e.db.Items(game.ID))); n != 3 {
		t.Fatalf("a refused undo changed items: %d", n)
	}
	res = mustDo[store.UndoResult](t)(e.a.UndoAISession(session, true))
	if len(res.Undone) != 3 {
		t.Fatalf("forced undo of the session = %+v", res)
	}
	got := mustDo[store.Item](t)(e.db.Item(x.ID))
	if got.Note != "" || got.Type != store.TypeImprove || got.Title != "切枪卡一帧" {
		t.Fatalf("after undoing the session: %+v", got)
	}
	// The other conversation's item stays.
	if titles := titlesOf(t, e.db, game.ID); titles != "切枪卡一帧别的对话记的" {
		t.Fatalf("items = %s", titles)
	}
}

func TestMCPPrompts(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	it := mustDo[store.Item](t)
	doing := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "正在做的"}))
	it(e.db.SetItemStatus(doing.ID, store.StatusDoing))
	first := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "先做的"}))
	later := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "等前置的"}))
	mustDo[store.Dep](t)(e.db.AddDep(first.ID, later.ID))
	ctx := context.Background()

	list, err := e.cs.ListPrompts(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range list.Prompts {
		names = append(names, p.Name)
	}
	slices.Sort(names)
	if strings.Join(names, ",") != "start_next,wrap_up" {
		t.Fatalf("prompts = %v", names)
	}

	text := func(name string, args map[string]string) string {
		t.Helper()
		res, err := e.cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return res.Messages[0].Content.(*sdk.TextContent).Text
	}
	got := text("start_next", map[string]string{"project": "规则恐怖"})
	for _, want := range []string{"规则恐怖", "#" + itoa(doing.ID) + " 正在做的", "先做的", "提醒我在 Vibe Atlas 里把它标为进行中"} {
		if !strings.Contains(got, want) {
			t.Fatalf("start_next lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "等前置的") {
		t.Fatalf("start_next offers an item waiting for another:\n%s", got)
	}
	if _, err := e.cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: "start_next"}); err == nil || !strings.Contains(err.Error(), "project") {
		t.Fatalf("start_next without a project = %v", err)
	}

	e.svc.SetTier(mcp.TierFull)
	if got := text("start_next", map[string]string{"project": itoa(game.ID)}); !strings.Contains(got, "set_item_status") {
		t.Fatalf("start_next at full:\n%s", got)
	}
	e.ok("set_item_status", map[string]any{"ids": []int64{first.ID}, "status": "doing"}, nil)
	got = text("wrap_up", nil)
	for _, want := range []string{"开始「先做的」", "set_item_status", "create_items"} {
		if !strings.Contains(got, want) {
			t.Fatalf("wrap_up lacks %q:\n%s", want, got)
		}
	}
	// Another conversation did nothing.
	other := connect(t, e.svc, "codex")
	res, err := other.GetPrompt(ctx, &sdk.GetPromptParams{Name: "wrap_up"})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Messages[0].Content.(*sdk.TextContent).Text; !strings.Contains(got, "还没有通过 Vibe Atlas 改过什么") {
		t.Fatalf("wrap_up of another conversation:\n%s", got)
	}

	e.svc.SetTier(mcp.TierOff)
	if list, err := e.cs.ListPrompts(ctx, nil); err == nil && len(list.Prompts) != 0 {
		t.Fatalf("prompts while off = %d", len(list.Prompts))
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

func TestMCPImages(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	shot := writePNG(t, t.TempDir(), "截图.png")

	var made struct{ Items []itemV }
	e.ok("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{
		{"title": "切枪卡顿", "note": "复现：连按 1 2", "images": []string{shot}}}}, &made)
	it := mustDo[store.Item](t)(e.db.Item(made.Items[0].ID))
	names := imageName.FindAllStringSubmatch(it.Note, -1)
	if !strings.HasPrefix(it.Note, "复现：连按 1 2\n\n![](image:") || len(names) != 1 {
		t.Fatalf("note = %q", it.Note)
	}
	if _, err := os.Stat(filepath.Join(imageDir(e.dir), names[0][1])); err != nil {
		t.Fatalf("picture not kept: %v", err)
	}
	// Pictures alone, after the notes.
	e.ok("update_item", map[string]any{"id": it.ID, "images": []string{shot}}, nil)
	if got := mustDo[store.Item](t)(e.db.Item(it.ID)).Note; strings.Count(got, "![](image:") != 2 {
		t.Fatalf("note = %q", got)
	}
	// get_item hands them back as paths on this machine.
	var read struct{ Note string }
	e.ok("get_item", map[string]any{"id": it.ID}, &read)
	if !strings.Contains(read.Note, filepath.ToSlash(imageDir(e.dir))) && !strings.Contains(read.Note, imageDir(e.dir)) {
		t.Fatalf("get_item note = %q", read.Note)
	}

	e.fails("update_item", map[string]any{"id": it.ID, "images": []string{"截图.png"}}, "完整路径")
	e.fails("update_item", map[string]any{"id": it.ID, "images": []string{filepath.Join(t.TempDir(), "没有.png")}}, "读不了图片")
	text := filepath.Join(t.TempDir(), "说明.txt")
	os.WriteFile(text, []byte("不是图片"), 0o644)
	e.fails("update_item", map[string]any{"id": it.ID, "images": []string{text}}, "不支持")
	e.fails("update_item", map[string]any{"id": it.ID, "images": slices.Repeat([]string{shot}, 11)}, "最多")
}

func TestMCPSessionLink(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	var made struct{ Items []itemV }
	e.ok("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "切枪卡顿"}}}, &made)
	id := made.Items[0].ID

	// In memory, nothing tells the conversation.
	e.fails("update_item", map[string]any{"id": id, "linkSession": true}, "拿不到你当前对话的链接")
	e.fails("update_item", map[string]any{"id": id, "linkSession": true, "deeplink": "https://example.com"}, "二选一")

	// Through the bridge, which Claude Code started with its session.
	h := mcp.NewHost(e.svc, e.dir, "test")
	if _, err := h.Start(mcp.NewToken()); err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	const session = "0b8a3e52-6f0d-4c3a-9a51-2f0c3d4e5f60"
	headers := http.Header{}
	headers.Set(mcp.HeaderAgentSession, "claude-session:"+session)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ct, st := sdk.NewInMemoryTransports()
	done := make(chan struct{})
	go func() {
		(&mcp.Bridge{DataDir: e.dir, Stdio: st, Headers: headers}).Run(ctx)
		close(done)
	}()
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "claude-code", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	if msg := callTool(t, cs, "update_item", map[string]any{"id": id, "linkSession": true}, nil); msg != "" {
		t.Fatal(msg)
	}
	if got := mustDo[store.Item](t)(e.db.Item(id)).Deeplink; got != "claude-session:"+session {
		t.Fatalf("deeplink = %q", got)
	}
	var more struct{ Items []itemV }
	if msg := callTool(t, cs, "create_items", map[string]any{"project": "规则恐怖",
		"items": []map[string]any{{"title": "顺手记的", "linkSession": true}}}, &more); msg != "" {
		t.Fatal(msg)
	}
	if got := mustDo[store.Item](t)(e.db.Item(more.Items[0].ID)).Deeplink; got != "claude-session:"+session {
		t.Fatalf("deeplink of the item made = %q", got)
	}
	cs.Close()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the bridge did not end")
	}
}

// AgentHeaders reads the conversation Claude Code passes its servers.
func TestMCPAgentHeaders(t *testing.T) {
	t.Setenv("CLAUDE_CODE_SESSION_ID", "0b8a3e52-6f0d-4c3a-9a51-2f0c3d4e5f60")
	t.Setenv("CODEX_THREAD_ID", "")
	h := mcp.AgentHeaders()
	if got := h.Get(mcp.HeaderAgentSession); got != "claude-session:0b8a3e52-6f0d-4c3a-9a51-2f0c3d4e5f60" {
		t.Fatalf("session = %q", got)
	}
	if h.Get(mcp.HeaderCwd) == "" {
		t.Fatal("no folder")
	}
	t.Setenv("CLAUDE_CODE_SESSION_ID", "not a session")
	if got := mcp.AgentHeaders().Get(mcp.HeaderAgentSession); got != "" {
		t.Fatalf("bad session passed on: %q", got)
	}
}
