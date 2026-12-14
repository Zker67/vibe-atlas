package store

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestAtomic(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "切枪", Note: "原备注"}))

	// Committed: every change is kept.
	if err := s.Atomic(func(tx *Store) error {
		if _, err := tx.WriteItemNote(it.ID, "补充", false, 0); err != nil {
			return err
		}
		_, err := tx.SetItemTitle(it.ID, "切枪卡顿")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := must(s.Item(it.ID)); got.Title != "切枪卡顿" || got.Note != "原备注\n\n补充" {
		t.Fatalf("after commit: %+v", got)
	}

	// A later step fails: the earlier ones are undone too.
	before := must(s.Item(it.ID))
	err := s.Atomic(func(tx *Store) error {
		if _, err := tx.WriteItemNote(it.ID, "又一段", false, 0); err != nil {
			return err
		}
		_, err := tx.SetItemType(it.ID, "nope")
		return err
	})
	if err == nil {
		t.Fatal("a bad type went through")
	}
	if got := must(s.Item(it.ID)); got.Note != before.Note || got.UpdatedAt != before.UpdatedAt || got.Type != before.Type {
		t.Fatalf("after rollback: %+v, want %+v", got, before)
	}

	// A call that fails within leaves nothing of itself behind, and the
	// transaction goes on: CreateItems fails on its second item.
	if err := s.Atomic(func(tx *Store) error {
		if _, err := tx.CreateItems(p.ID, []BatchItem{{NewItem: NewItem{Title: "好的"}}, {NewItem: NewItem{Title: "坏的"}, Module: "不存在"}}); err == nil {
			return errors.New("the batch went through")
		}
		_, err := tx.CreateItem(NewItem{ProjectID: p.ID, Title: "接着建"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, x := range must(s.Items(p.ID)) {
		titles = append(titles, x.Title)
	}
	if strings.Join(titles, ",") != "切枪卡顿,接着建" {
		t.Fatalf("items = %v", titles)
	}

	// fn panics: rolled back, and the connection is free again.
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the panic did not pass on")
			}
		}()
		_ = s.Atomic(func(tx *Store) error {
			if _, err := tx.SetItemTitle(it.ID, "不该留下"); err != nil {
				return err
			}
			panic("boom")
		})
	}()
	if got := must(s.Item(it.ID)); got.Title != "切枪卡顿" {
		t.Fatalf("after a panic: %q", got.Title)
	}
	must(s.SetItemTitle(it.ID, "连接还能用"))

	// Not within another.
	if err := s.Atomic(func(tx *Store) error { return tx.Atomic(func(*Store) error { return nil }) }); !errors.Is(err, errNestedAtomic) {
		t.Fatalf("nested Atomic = %v", err)
	}
}

// The Store an Atomic call hands its function runs every query in the
// transaction: one that reached for the pool would wait for ever for the
// connection the transaction holds. Without a pool, it would panic instead.
// These are the methods the app's MCP tools reach through Atlas.
func TestAtomicNeverTouchesPool(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	other := must(s.CreateProject("关卡工具"))
	a := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "A", Note: "备注里的字"}))
	b := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "B"}))
	c := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "C"}))
	d := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "D"}))
	if err := s.Atomic(func(tx *Store) error {
		if tx.db != nil {
			t.Fatal("the Store of Atomic has the pool")
		}
		steps := []func() error{
			func() error { _, err := tx.Orgs(); return err },
			func() error { _, err := tx.Projects(); return err },
			func() error { _, err := tx.Project(p.ID); return err },
			func() error { _, err := tx.Modules(p.ID); return err },
			func() error { _, err := tx.Items(p.ID); return err },
			func() error { _, err := tx.AllItems(); return err },
			func() error { _, err := tx.Item(a.ID); return err },
			func() error { _, err := tx.Deps(p.ID); return err },
			func() error { _, err := tx.Overview(p.ID); return err },
			func() error { _, err := tx.SearchNotes("备注"); return err },
			func() error { _, err := tx.DueItems(); return err },
			func() error { _, _, err := tx.Setting("theme"); return err },
			func() error { return tx.SetSetting("probe", "1") },
			func() error {
				_, err := tx.CreateItems(p.ID, []BatchItem{{NewItem: NewItem{Title: "E"}, Module: "武器", CreateModule: true}})
				return err
			},
			func() error { _, err := tx.SetItemTitle(a.ID, "A2"); return err },
			func() error { _, err := tx.SetItemType(a.ID, TypeBug); return err },
			func() error { _, err := tx.SetItemModule(a.ID, 0); return err },
			func() error { _, err := tx.SetItemDeeplink(a.ID, "https://example.com"); return err },
			func() error { _, err := tx.WriteItemNote(a.ID, "补充", false, 0); return err },
			func() error { _, err := tx.SetItemStatus(a.ID, StatusDoing); return err },
			func() error { _, err := tx.SetItemStatus(a.ID, StatusDone); return err },
			func() error { _, err := tx.ReopenItem(a.ID); return err },
			func() error { _, err := tx.ScheduleItem(b.ID, 4102444800000); return err },
			func() error { _, err := tx.WriteProjectDescription(p.ID, "说明", false, 0); return err },
			func() error { _, err := tx.SetProjectStage(p.ID, StageTesting); return err },
			func() error { _, err := tx.RenameProject(p.ID, "规则恐怖 2"); return err },
			func() error { _, err := tx.CreateModule(p.ID, "UI"); return err },
			func() error { _, err := tx.AddDep(a.ID, c.ID); return err },
			func() error { return tx.RemoveDep(a.ID, c.ID) },
			func() error { return tx.MoveItem(c.ID, a.ID, PlaceBefore) },
			func() error { _, err := tx.MoveItemsToProject([]int64{d.ID}, other.ID); return err },
			func() error { _, err := tx.TrashItems([]int64{b.ID}); return err },
			func() error {
				return tx.RecordAIChange(AIChangeDraft{Client: "x", Action: "update_item", Target: "item", TargetID: a.ID, ProjectID: p.ID})
			},
			func() error { _, err := tx.AIChanges(AIChangeFilter{}); return err },
		}
		for i, step := range steps {
			if err := step(); err != nil {
				t.Fatalf("step %d: %v", i, err)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := must(s.Item(a.ID)); got.Title != "A2" {
		t.Fatalf("not committed: %+v", got)
	}
}

func TestOpenUpgradesVersion13(t *testing.T) {
	path := filepath.Join(t.TempDir(), "atlas.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	for v := 0; v < 13; v++ {
		if rebuilds[v] {
			if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(migrations[v]); err != nil {
			t.Fatalf("migration %d: %v", v, err)
		}
		if rebuilds[v] {
			if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, q := range []string{
		`PRAGMA user_version = 13`,
		`INSERT INTO ai_changes (at, source, client, action, target, target_id, project_id, session)
			VALUES (1000, 'mcp', 'claude-code', 'create_items', 'item', 1, 10, 'abc')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	db.Close()

	s := must(Open(path))
	if v := must(s.Version()); v != schemaVersion {
		t.Fatalf("version = %d, want %d", v, schemaVersion)
	}
	shape := tableShape(t, s.db)
	if shape["ai_changes_by_agent_session"] != "index" {
		t.Fatalf("index = %q", shape["ai_changes_by_agent_session"])
	}
	list := must(s.AIChanges(AIChangeFilter{}))
	if len(list) != 1 || list[0].Session != "abc" || list[0].AgentSession != "" || list[0].Client != "claude-code" {
		t.Fatalf("changes = %+v", list)
	}
	s.Close()

	// A later version of the app wrote it: this one does not open it.
	db, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion+1)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "更新版本") {
		t.Fatalf("Open of version %d = %v", schemaVersion+1, err)
	}
}

func TestAIChangesOfAConversation(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "切枪"}))
	for _, d := range []AIChangeDraft{
		{Client: "claude-code", Session: "bridge1", AgentSession: "claude-session:one", Action: "update_item", Target: "item", TargetID: it.ID, ProjectID: p.ID},
		{Client: "claude-code", Session: "bridge2", AgentSession: "claude-session:one", Action: "update_item", Target: "item", TargetID: it.ID, ProjectID: p.ID},
		{Client: "codex", Session: "bridge3", Action: "update_item", Target: "item", TargetID: it.ID, ProjectID: p.ID},
	} {
		if err := s.RecordAIChange(d); err != nil {
			t.Fatal(err)
		}
	}
	list := must(s.AIChanges(AIChangeFilter{AgentSession: "claude-session:one"}))
	if len(list) != 2 || list[0].Session != "bridge2" || list[1].Session != "bridge1" || list[0].AgentSession != "claude-session:one" {
		t.Fatalf("of the conversation = %+v", list)
	}
	bridge := must(s.AIChanges(AIChangeFilter{Session: "bridge3"}))
	if len(bridge) != 1 || bridge[0].AgentSession != "" {
		t.Fatalf("of the bridge = %+v", bridge)
	}
	// Undone, it is still listed, marked.
	res := must(s.UndoAIChanges([]int64{bridge[0].ID}, true))
	if len(res.Undone) != 1 {
		t.Fatalf("undo = %+v", res)
	}
	if list := must(s.AIChanges(AIChangeFilter{Session: "bridge3"})); list[0].UndoneAt == 0 {
		t.Fatalf("not marked undone: %+v", list)
	}
}
