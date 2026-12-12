package main

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Zker67/vibe-atlas/internal/mcp"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// broadcasts records the projects the windows are told changed, and, for
// each, whether the AI changes kept by then number at least the ones the
// test expects: the windows fetch what changed as they are told.
type broadcasts struct {
	t        *testing.T
	db       *store.Store
	projects []int64
	// records is how many AI changes each broadcast found.
	records []int
}

func watchBroadcasts(t *testing.T, db *store.Store) *broadcasts {
	b := &broadcasts{t: t, db: db}
	prev := broadcastChanged
	broadcastChanged = func(c Change) {
		b.projects = append(b.projects, c.ProjectID)
		// Read as a window would. Told within the transaction, this would
		// wait for the connection the transaction holds.
		got := make(chan int, 1)
		go func() { n, _ := db.AIChangeCount(0); got <- n }()
		select {
		case n := <-got:
			b.records = append(b.records, n)
		case <-time.After(2 * time.Second):
			t.Errorf("told of project %d before the change was kept", c.ProjectID)
			b.records = append(b.records, -1)
		}
	}
	t.Cleanup(func() { broadcastChanged = prev })
	return b
}

func (b *broadcasts) reset() { b.projects, b.records = nil, nil }

func (e *mcpEnv) records() int {
	e.t.Helper()
	return mustDo[int](e.t)(e.db.AIChangeCount(0))
}

// A later step of update_item or update_project fails: nothing it did
// before is kept, nothing is recorded, the windows are not told.
func TestMCPUpdateIsAtomic(t *testing.T) {
	e := newMCPEnv(t, mcp.TierFull)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	mustDo[store.Project](t)(e.db.CreateProject("关卡工具"))
	it := mustDo[store.Item](t)(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "切枪", Note: "用户写的"}))
	seen := watchBroadcasts(t, e.db)

	for _, args := range []map[string]any{
		{"id": it.ID, "note": "AI 补充", "title": "   "},                      // the title fails after the notes
		{"id": it.ID, "note": "AI 补充", "title": "切枪卡顿", "module": "不存在的模块"}, // the module after both
	} {
		e.fails("update_item", args, "")
		got := mustDo[store.Item](t)(e.db.Item(it.ID))
		if got.Note != it.Note || got.Title != it.Title || got.UpdatedAt != it.UpdatedAt || got.AIChange != nil {
			t.Fatalf("after %v: %+v", args, got)
		}
	}
	// The project's description, then a name another project has.
	e.fails("update_project", map[string]any{"project": "规则恐怖", "description": "AI 写的说明", "name": "关卡工具"}, "")
	if p := mustDo[store.Project](t)(e.db.Project(game.ID)); p.Description != "" || p.UpdatedAt != game.UpdatedAt || p.Name != "规则恐怖" {
		t.Fatalf("project = %+v", p)
	}
	if n := e.records(); n != 0 || len(seen.projects) != 0 {
		t.Fatalf("records %d, told of %v", n, seen.projects)
	}
	// Then one that goes through, all of it.
	e.ok("update_item", map[string]any{"id": it.ID, "note": "AI 补充", "title": "切枪卡顿"}, nil)
	if got := mustDo[store.Item](t)(e.db.Item(it.ID)); got.Note != "用户写的\n\nAI 补充" || got.Title != "切枪卡顿" || got.AIChange == nil {
		t.Fatalf("after success: %+v", got)
	}
}

// Moving in a project, the third of three cannot go: none moves.
func TestMCPMoveIsAtomic(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	it := mustDo[store.Item](t)
	a := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "A"}))
	b := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "B"}))
	d := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "D"}))
	// A and B can go inside D; D cannot go inside itself.
	e.fails("move_items", map[string]any{"ids": []int64{a.ID, b.ID, d.ID}, "anchor": d.ID, "place": "inside"}, "")
	for _, was := range []store.Item{a, b, d} {
		got := it(e.db.Item(was.ID))
		if got.ParentID != 0 || got.SortOrder != was.SortOrder {
			t.Fatalf("%s moved: %+v", was.Title, got)
		}
	}
	if n := e.records(); n != 0 {
		t.Fatalf("records = %d", n)
	}
}

// failingRecords keeps no record of a change: the change must not be kept
// either.
type failingRecords struct{ mcpBackend }

func (failingRecords) RecordAIChange(store.AIChangeDraft) error { return errors.New("记录写不上") }

func (f failingRecords) Atomic(fn func(mcp.Backend) error) error {
	return f.mcpBackend.Atomic(func(b mcp.Backend) error { return fn(failingRecords{b.(mcpBackend)}) })
}

func TestMCPRecordFailureRollsBack(t *testing.T) {
	e := newMCPEnv(t, mcp.TierFull)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	it := mustDo[store.Item](t)(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "切枪", Note: "原备注"}))
	e.svc = mcp.NewService(failingRecords{mcpBackend{e.a}}, "test", mcp.TierFull)
	e.cs = connect(t, e.svc, "claude-code")

	e.fails("update_item", map[string]any{"id": it.ID, "note": "AI 补充"}, "记录写不上")
	e.fails("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "新的"}}}, "记录写不上")
	e.fails("set_item_status", map[string]any{"ids": []int64{it.ID}, "status": "doing"}, "记录写不上")
	e.fails("trash_items", map[string]any{"ids": []int64{it.ID}}, "记录写不上")
	got := mustDo[store.Item](t)(e.db.Item(it.ID))
	if got.Note != "原备注" || got.Status != store.StatusTodo || got.UpdatedAt != it.UpdatedAt {
		t.Fatalf("item = %+v", got)
	}
	if n := len(mustDo[[]store.Item](t)(e.db.Items(game.ID))); n != 1 {
		t.Fatalf("items = %d", n)
	}
	// Recording outside a transaction is refused.
	if err := (mcpBackend{e.a}).RecordAIChange(store.AIChangeDraft{Action: "x", Target: "item"}); err == nil {
		t.Fatal("a record outside a transaction was kept")
	}
}

// Each item of set_item_status changes on its own, with its record.
func TestMCPStatusPartial(t *testing.T) {
	e := newMCPEnv(t, mcp.TierFull)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	it := mustDo[store.Item](t)
	a := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "A"}))
	b := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "B"}))
	var out struct {
		Items  []itemV
		Failed []struct{ ID int64 }
	}
	e.ok("set_item_status", map[string]any{"ids": []int64{a.ID, 999, b.ID}, "status": "doing"}, &out)
	if len(out.Items) != 2 || len(out.Failed) != 1 || out.Failed[0].ID != 999 {
		t.Fatalf("out = %+v", out)
	}
	list := mustDo[[]store.AIChangeEntry](t)(e.db.AIChanges(store.AIChangeFilter{}))
	if len(list) != 2 || list[0].TargetID != b.ID || list[1].TargetID != a.ID {
		t.Fatalf("records = %+v", list)
	}
}

// Each tool that changes something tells the windows of each project it
// changed once, after the change and its record are kept.
func TestMCPChangedAfterCommit(t *testing.T) {
	e := newMCPEnv(t, mcp.TierFull)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	other := mustDo[store.Project](t)(e.db.CreateProject("关卡工具"))
	it := mustDo[store.Item](t)
	a := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "A"}))
	b := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "B"}))
	seen := watchBroadcasts(t, e.db)

	for _, c := range []struct {
		tool string
		args map[string]any
		want []int64
	}{
		{"create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "C"}, {"title": "D", "module": "武器", "createModule": true}}}, []int64{game.ID}},
		{"update_item", map[string]any{"id": a.ID, "note": "补充", "title": "A2"}, []int64{game.ID}},
		{"set_item_status", map[string]any{"ids": []int64{a.ID}, "status": "doing"}, []int64{game.ID}},
		{"update_project", map[string]any{"project": "规则恐怖", "description": "说明", "stage": "testing"}, []int64{0, game.ID}},
		{"create_module", map[string]any{"project": "规则恐怖", "name": "UI"}, []int64{game.ID}},
		{"link_items", map[string]any{"before": a.ID, "after": b.ID}, []int64{game.ID}},
		{"move_items", map[string]any{"ids": []int64{b.ID}, "project": "关卡工具"}, []int64{game.ID, other.ID}},
		{"trash_items", map[string]any{"ids": []int64{a.ID}}, []int64{game.ID}},
	} {
		before := e.records()
		seen.reset()
		e.ok(c.tool, c.args, nil)
		got := slices.Clone(seen.projects)
		slices.Sort(got)
		want := slices.Clone(c.want)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("%s told of %v, want each of %v once", c.tool, seen.projects, c.want)
		}
		for _, n := range seen.records {
			if n <= before {
				t.Fatalf("%s told the windows before its record was kept (%d ≤ %d)", c.tool, n, before)
			}
		}
	}
}
