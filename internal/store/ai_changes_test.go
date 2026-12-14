package store

import (
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestOpenUpgradesVersion12(t *testing.T) {
	path := filepath.Join(t.TempDir(), "atlas.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	for v := 0; v < 12; v++ {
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
		`PRAGMA user_version = 12`,
		`INSERT INTO projects (id, name, description, folder_path, sort_order, created_at, updated_at, org_id, stage, stage_at, kind)
			VALUES (10, '规则恐怖', '说明', '', 1, 1000, 1000, 1, 'developing', 1000, 'project')`,
		`INSERT INTO items (id, project_id, type, status, title, note, sort_order, created_at, updated_at)
			VALUES (1, 10, 'bug', 'todo', '切枪卡顿', '备注', 1, 1000, 1000)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	before := tableShape(t, db)
	db.Close()

	s := must(Open(path))
	defer s.Close()
	if v := must(s.Version()); v != schemaVersion {
		t.Fatalf("version = %d, want %d", v, schemaVersion)
	}
	after := tableShape(t, s.db)
	if got := after["ai_changes"]; got != "id,at,source,client,action,target,target_id,project_id,before,after,session,prev_at,undone_at,agent_session rows 0" {
		t.Fatalf("ai_changes = %q", got)
	}
	for _, name := range []string{"ai_changes_by_at", "ai_changes_by_target", "ai_changes_by_session"} {
		if after[name] != "index" {
			t.Fatalf("%s = %q", name, after[name])
		}
	}
	// Migration 14 adds the repeat of recurring items (TestMigration14AddsRepeat).
	for _, name := range []string{"items", "trash"} {
		if !strings.HasPrefix(after[name], before[name][:strings.LastIndex(before[name], " rows")]+",") {
			t.Fatalf("%s: before %q, after %q", name, before[name], after[name])
		}
		delete(before, name)
	}
	for name, v := range before {
		if name == "settings" { // Open marks settings once
			continue
		}
		if after[name] != v {
			t.Fatalf("%s: before %q, after %q", name, v, after[name])
		}
	}
	it := must(s.Item(1))
	if it.Title != "切枪卡顿" || it.Note != "备注" || it.AIChange != nil {
		t.Fatalf("item = %+v", it)
	}
}

func TestAIChangeShowsUntilTheUserChangesAgain(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "切枪卡顿"}))
	if it.AIChange != nil {
		t.Fatalf("new item has an AI change: %+v", it.AIChange)
	}

	tick := time.UnixMilli(5000)
	s.SetClock(func() time.Time { tick = tick.Add(time.Millisecond); return tick })

	it = must(s.SetItemStatus(it.ID, StatusDoing))
	if err := s.RecordAIChange(AIChangeDraft{At: it.UpdatedAt, Client: "claude-code", Action: "set_item_status",
		Target: "item", TargetID: it.ID, ProjectID: p.ID,
		Before: map[string]any{"status": "todo"}, After: map[string]any{"status": "doing"}}); err != nil {
		t.Fatal(err)
	}
	got := must(s.Item(it.ID))
	if got.AIChange == nil || got.AIChange.Client != "claude-code" || got.AIChange.Action != "set_item_status" || got.AIChange.At != it.UpdatedAt {
		t.Fatalf("AIChange = %+v", got.AIChange)
	}
	// Every list of items carries it.
	for name, list := range map[string][]Item{
		"Items":    must(s.Items(p.ID)),
		"AllItems": must(s.AllItems()),
		"OrgItems": must(s.OrgItems(PersonalOrg)),
	} {
		if len(list) != 1 || list[0].AIChange == nil {
			t.Fatalf("%s = %+v", name, list)
		}
	}

	// The user changes the item: the change is no longer its last.
	must(s.SetItemTitle(it.ID, "切枪卡一帧"))
	if got := must(s.Item(it.ID)); got.AIChange != nil {
		t.Fatalf("after the user's change, AIChange = %+v", got.AIChange)
	}

	// A project shows its own.
	pr := must(s.WriteProjectDescription(p.ID, "开发中的恐怖游戏", false, 0))
	if err := s.RecordAIChange(AIChangeDraft{At: pr.UpdatedAt, Client: "codex", Action: "update_project",
		Target: "project", TargetID: p.ID, ProjectID: p.ID}); err != nil {
		t.Fatal(err)
	}
	if got := must(s.Project(p.ID)); got.AIChange == nil || got.AIChange.Client != "codex" {
		t.Fatalf("project AIChange = %+v", got.AIChange)
	}
	if got := must(s.Projects()); got[0].AIChange == nil {
		t.Fatalf("Projects()[0] = %+v", got[0])
	}

	if n := must(s.AIChangeCount(0)); n != 2 {
		t.Fatalf("AIChangeCount = %d, want 2", n)
	}
	if n := must(s.PurgeAIChangesBefore(tick.UnixMilli() + 1)); n != 2 {
		t.Fatalf("purged %d, want 2", n)
	}
	if got := must(s.Project(p.ID)); got.AIChange != nil {
		t.Fatalf("after purge, project AIChange = %+v", got.AIChange)
	}
	if err := s.RecordAIChange(AIChangeDraft{Target: "org", TargetID: 1}); err == nil {
		t.Fatal("unknown target recorded")
	}
}

func TestWriteItemNote(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "切枪卡顿"}))

	tick := time.UnixMilli(5000)
	s.SetClock(func() time.Time { tick = tick.Add(time.Millisecond); return tick })

	// Appending to no notes is the text alone; then apart by a blank line.
	it = must(s.WriteItemNote(it.ID, "第一段", false, 0))
	it = must(s.WriteItemNote(it.ID, "第二段", false, 0))
	if it.Note != "第一段\n\n第二段" {
		t.Fatalf("note = %q", it.Note)
	}
	// Replacing with the time read.
	read := it.UpdatedAt
	it = must(s.WriteItemNote(it.ID, "重写", true, read))
	if it.Note != "重写" {
		t.Fatalf("note = %q", it.Note)
	}
	// With a time older than the last change: a conflict, nothing written.
	_, err := s.WriteItemNote(it.ID, "旧的覆盖", true, read)
	c, ok := IsConflict(err)
	if !ok || c.Current != "重写" || c.UpdatedAt != it.UpdatedAt {
		t.Fatalf("err = %v, conflict = %+v", err, c)
	}
	if got := must(s.Item(it.ID)); got.Note != "重写" {
		t.Fatalf("note after conflict = %q", got.Note)
	}
	if _, err := s.WriteItemNote(999, "x", false, 0); err != ErrNotFound {
		t.Fatalf("missing item: %v", err)
	}

	// The project's description, likewise.
	pr := must(s.WriteProjectDescription(p.ID, "说明", false, 0))
	if _, err := s.WriteProjectDescription(p.ID, "覆盖", true, pr.UpdatedAt-1); err == nil {
		t.Fatal("stale description written")
	} else if _, ok := IsConflict(err); !ok {
		t.Fatalf("err = %v", err)
	}
	pr = must(s.WriteProjectDescription(p.ID, "补充", false, 0))
	if pr.Description != "说明\n\n补充" {
		t.Fatalf("description = %q", pr.Description)
	}
}

func TestCreateItems(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	weapons := must(s.CreateModule(p.ID, "武器"))

	items := must(s.CreateItems(p.ID, []BatchItem{
		{NewItem: NewItem{Title: "武器手感", Type: TypeImprove}, Module: "武器"},
		{NewItem: NewItem{Title: "切枪卡一帧", Type: TypeBug}, Parent: 1, Module: "武器"},
		{NewItem: NewItem{Title: "关卡二的门", Status: StatusDoing}, Module: "关卡", CreateModule: true},
	}))
	if len(items) != 3 {
		t.Fatalf("items = %+v", items)
	}
	if items[0].ModuleID != weapons.ID || items[1].ParentID != items[0].ID || items[1].Type != TypeBug {
		t.Fatalf("items = %+v", items)
	}
	if items[2].Status != StatusDoing || items[2].StartedAt == 0 || items[2].ModuleID == 0 {
		t.Fatalf("third = %+v", items[2])
	}
	if mods := must(s.Modules(p.ID)); len(mods) != 2 || mods[1].Name != "关卡" {
		t.Fatalf("modules = %+v", mods)
	}

	// One bad item: none is added, and the module it would make is not.
	_, err := s.CreateItems(p.ID, []BatchItem{
		{NewItem: NewItem{Title: "好的"}, Module: "新模块", CreateModule: true},
		{NewItem: NewItem{Title: "   "}},
	})
	if err == nil || !strings.Contains(err.Error(), "第 2 条") {
		t.Fatalf("err = %v", err)
	}
	_, err = s.CreateItems(p.ID, []BatchItem{{NewItem: NewItem{Title: "好的"}, Module: "新模块", CreateModule: true},
		{NewItem: NewItem{Title: "没有的模块"}, Module: "不存在"}})
	if err == nil || !strings.Contains(err.Error(), "没有「不存在」模块") {
		t.Fatalf("err = %v", err)
	}
	if got := must(s.Items(p.ID)); len(got) != 3 {
		t.Fatalf("items after failures = %d, want 3", len(got))
	}
	if mods := must(s.Modules(p.ID)); len(mods) != 2 {
		t.Fatalf("modules after failures = %+v", mods)
	}
	// A parent after its child.
	if _, err := s.CreateItems(p.ID, []BatchItem{{NewItem: NewItem{Title: "子"}, Parent: 1}}); err == nil {
		t.Fatal("item under itself added")
	}
	if _, err := s.CreateItems(p.ID, nil); err == nil {
		t.Fatal("empty batch added")
	}
}

// tableShape maps each table of db to its columns and row count, and each
// index to "index".
func tableShape(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	out := map[string]string{}
	rows, err := db.Query(`SELECT type, name FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var kind, name string
		if err := rows.Scan(&kind, &name); err != nil {
			t.Fatal(err)
		}
		out[name] = kind
		if kind == "table" {
			tables = append(tables, name)
		}
	}
	rows.Close()
	for _, name := range tables {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		var cols string
		if err := db.QueryRow(`SELECT group_concat(name, ',') FROM pragma_table_info(?)`, name).Scan(&cols); err != nil {
			t.Fatal(err)
		}
		out[name] = cols + " rows " + strconv.Itoa(n)
	}
	return out
}
