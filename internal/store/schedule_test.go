package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestScheduleLifecycleAndClaimDue(t *testing.T) {
	s, _ := newStore(t)
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })

	p := must(s.CreateProject("定时测试"))
	m := must(s.CreateModule(p.ID, "后端"))
	a := must(s.CreateItem(NewItem{ProjectID: p.ID, ModuleID: m.ID, Title: "检查部署脚本"}))

	// Direct status switch to scheduled without a time fails.
	if _, err := s.SetItemStatus(a.ID, StatusScheduled); err == nil {
		t.Fatal("SetItemStatus(scheduled) without scheduledAt should fail")
	}

	target := now.Add(30 * time.Minute).UnixMilli()
	a = must(s.ScheduleItem(a.ID, target))
	if a.Status != StatusScheduled || a.ScheduledAt != target || a.RemindedAt != 0 {
		t.Fatalf("after ScheduleItem: %+v", a)
	}

	// Counts reflect scheduled status in project, module and overview.
	proj := must(s.Project(p.ID))
	if proj.Counts != (Counts{Scheduled: 1}) {
		t.Fatalf("project counts = %+v, want Scheduled=1", proj.Counts)
	}
	mods := must(s.Modules(p.ID))
	if len(mods) != 1 || mods[0].Counts != (Counts{Scheduled: 1}) {
		t.Fatalf("module counts = %+v", mods)
	}
	ov := must(s.Overview(p.ID))
	if ov.Totals != (Counts{Scheduled: 1}) || len(ov.Scheduled) != 1 || ov.Scheduled[0].ID != a.ID {
		t.Fatalf("overview = %+v", ov)
	}

	// Before target: nothing due.
	if due := must(s.DueItems()); len(due) != 0 {
		t.Fatalf("due before target = %+v", due)
	}
	if claimed := must(s.ClaimDueItems()); len(claimed) != 0 {
		t.Fatalf("claimed before target = %+v", claimed)
	}

	// Advance to target: DueItems & ClaimDueItems see it once.
	now = now.Add(30 * time.Minute)
	due := must(s.DueItems())
	if len(due) != 1 || due[0].Item.ID != a.ID || due[0].ProjectName != "定时测试" {
		t.Fatalf("due at target = %+v", due)
	}
	claimed := must(s.ClaimDueItems())
	if len(claimed) != 1 || claimed[0].Item.ID != a.ID || claimed[0].Item.RemindedAt != now.UnixMilli() {
		t.Fatalf("claimed = %+v", claimed)
	}
	// Claiming again does not fire twice, though DueItems still reports it as due.
	if again := must(s.ClaimDueItems()); len(again) != 0 {
		t.Fatalf("second ClaimDueItems = %+v, want empty", again)
	}
	if stillDue := must(s.DueItems()); len(stillDue) != 1 {
		t.Fatalf("DueItems after claim = %+v, want 1", stillDue)
	}

	// Snooze clears remindedAt and schedules for later.
	later := now.Add(15 * time.Minute).UnixMilli()
	a = must(s.SnoozeItem(a.ID, later))
	if a.Status != StatusScheduled || a.ScheduledAt != later || a.RemindedAt != 0 {
		t.Fatalf("after SnoozeItem: %+v", a)
	}
	if due := must(s.DueItems()); len(due) != 0 {
		t.Fatalf("due after snooze = %+v, want empty", due)
	}
	now = now.Add(15 * time.Minute)
	if claimed := must(s.ClaimDueItems()); len(claimed) != 1 {
		t.Fatalf("claimed after snooze = %+v, want 1", claimed)
	}

	// Switching to doing clears schedule and keeps it manual.
	a = must(s.SetItemStatus(a.ID, StatusDoing))
	if a.Status != StatusDoing || a.ScheduledAt != 0 || a.RemindedAt != 0 || a.StartedAt == 0 {
		t.Fatalf("after SetItemStatus(doing): %+v", a)
	}
	if due := must(s.DueItems()); len(due) != 0 {
		t.Fatalf("due after doing = %+v", due)
	}

	// UnscheduleItem returns scheduled to todo.
	a = must(s.ScheduleItem(a.ID, now.Add(time.Hour).UnixMilli()))
	a = must(s.UnscheduleItem(a.ID))
	if a.Status != StatusTodo || a.ScheduledAt != 0 || a.RemindedAt != 0 {
		t.Fatalf("after UnscheduleItem: %+v", a)
	}
}

func TestScheduleTrashAndCarryDone(t *testing.T) {
	s, _ := newStore(t)
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })

	p := must(s.CreateProject("回收与子项"))
	parent := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "父任务"}))
	child := must(s.CreateItem(NewItem{
		ProjectID:   p.ID,
		ParentID:    parent.ID,
		Title:       "定时子任务",
		Status:      StatusScheduled,
		ScheduledAt: now.Add(time.Hour).UnixMilli(),
	}))

	// Trash & restore keeps scheduled status and timestamp.
	batch := must(s.TrashItems([]int64{child.ID}))
	entries := must(s.Trash())
	if len(entries) != 1 || entries[0].Item.Status != StatusScheduled || entries[0].Item.ScheduledAt != child.ScheduledAt {
		t.Fatalf("trash entry = %+v", entries)
	}
	restored := must(s.RestoreBatch(batch))
	if len(restored) != 1 || restored[0].Status != StatusScheduled || restored[0].ScheduledAt != child.ScheduledAt {
		t.Fatalf("restored = %+v", restored)
	}

	// Completing parent carries scheduled child to done and clears schedule; reopening returns child to todo.
	must(s.SetItemStatus(parent.ID, StatusDone))
	c := must(s.Item(child.ID))
	if c.Status != StatusDone || c.ScheduledAt != 0 || c.DoneWith != parent.ID {
		t.Fatalf("carried child = %+v", c)
	}
	must(s.ReopenItem(parent.ID))
	c = must(s.Item(child.ID))
	if c.Status != StatusTodo || c.ScheduledAt != 0 {
		t.Fatalf("uncarried child = %+v", c)
	}
}

func TestMigration11FromV11PreservesDataAndFKs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v11.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	// Apply migrations 0..10 to build a version 11 database.
	for v := 0; v < 11; v++ {
		if rebuilds[v] {
			if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(migrations[v]); err != nil {
			t.Fatalf("migration %d: %v", v, err)
		}
		if _, err := db.Exec(`PRAGMA user_version = ` + string(rune('0'+(v+1)/10)) + string(rune('0'+(v+1)%10))); err != nil {
			// use Sprintf-free simple exec below if needed
		}
		if rebuilds[v] {
			if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := db.Exec(`PRAGMA user_version = 11`); err != nil {
		t.Fatal(err)
	}
	// Seed project, parent/child items, dep, canvas, trash.
	if _, err := db.Exec(`INSERT INTO projects (id, name, sort_order, created_at, updated_at, org_id, stage, stage_at, kind)
		VALUES (10, '老项目', 1, 1000, 1000, 1, 'developing', 1000, 'project')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO items (id, project_id, type, status, title, sort_order, created_at, updated_at)
		VALUES (1, 10, 'improve', 'todo', '父项', 1, 1000, 1000),
		       (2, 10, 'bug', 'doing', '子项', 2, 1000, 1000)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE items SET parent_id = 1, started_at = 1100 WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO item_deps (from_id, to_id, created_at) VALUES (1, 2, 1000)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO item_canvas (item_id, x, y) VALUES (1, 10, 20)`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	// Opening with Store upgrades to the current version cleanly.
	s := must(Open(path))
	defer s.Close()
	if v := must(s.Version()); v != schemaVersion {
		t.Fatalf("version = %d, want %d", v, schemaVersion)
	}
	items := must(s.Items(10))
	if len(items) != 2 {
		t.Fatalf("items = %+v, want 2", items)
	}
	deps := must(s.Deps(10))
	if len(deps) != 1 || deps[0].FromID != 1 || deps[0].ToID != 2 {
		t.Fatalf("deps = %+v", deps)
	}
	// Scheduling works on migrated database.
	sch := must(s.ScheduleItem(1, 2000))
	if sch.Status != StatusScheduled || sch.ScheduledAt != 2000 {
		t.Fatalf("scheduled = %+v", sch)
	}
	// Foreign key cascade still works after rebuild.
	if err := s.DeleteProject(10); err != nil {
		t.Fatal(err)
	}
	if due := must(s.DueItems()); len(due) != 0 {
		t.Fatalf("due after project delete = %+v", due)
	}
}
