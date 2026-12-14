package store

import (
	"database/sql"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestCreateProject(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("  规则   恐怖 \n"))
	if p.Name != "规则 恐怖" {
		t.Fatalf("name = %q, want white space folded", p.Name)
	}
	if p.ID == 0 || p.CreatedAt == 0 || p.Counts != (Counts{}) {
		t.Fatalf("project = %+v", p)
	}
}

func TestCreateProjectRejects(t *testing.T) {
	s, _ := newStore(t)
	must(s.CreateProject("Rule Horror"))
	cases := map[string]string{
		"":                      "不能为空",
		"   ":                   "不能为空",
		"rule horror":           "已经有",
		"RULE  HORROR":          "已经有",
		strings.Repeat("长", 61): "不能超过",
		strings.Repeat("a", 61): "不能超过",
	}
	for name, want := range cases {
		_, err := s.CreateProject(name)
		wantUserErr(t, err, want)
	}
	// 60 characters is the limit, not past it.
	must(s.CreateProject(strings.Repeat("长", 60)))
}

func TestRenameProject(t *testing.T) {
	s, _ := newStore(t)
	a := must(s.CreateProject("A 项目"))
	b := must(s.CreateProject("B 项目"))
	// Renaming to its own name, in another case, is fine.
	if got := must(s.RenameProject(a.ID, "a 项目")); got.Name != "a 项目" {
		t.Fatalf("name = %q", got.Name)
	}
	_, err := s.RenameProject(b.ID, "A 项目")
	wantUserErr(t, err, "已经有")
	_, err = s.RenameProject(9999, "C")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("renaming a missing project: %v", err)
	}
}

func TestProjectDescriptionAndFolder(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	p = must(s.SetProjectDescription(p.ID, "# 规则恐怖\n\n一款**恐怖**游戏"))
	if p.Description != "# 规则恐怖\n\n一款**恐怖**游戏" {
		t.Fatalf("description = %q", p.Description)
	}

	dir := filepath.Join(t.TempDir(), "规则 恐怖")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p = must(s.SetProjectFolder(p.ID, dir))
	if p.FolderPath != dir || !p.FolderExists {
		t.Fatalf("folder = %q, exists = %v", p.FolderPath, p.FolderExists)
	}
	// A folder that disappears is kept, and reported missing.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	p = must(s.Project(p.ID))
	if p.FolderPath != dir || p.FolderExists {
		t.Fatalf("after removing the folder: %q, exists = %v", p.FolderPath, p.FolderExists)
	}
	_, err := s.SetProjectFolder(p.ID, "relative/path")
	wantUserErr(t, err, "完整路径")
	p = must(s.SetProjectFolder(p.ID, ""))
	if p.FolderPath != "" || p.FolderExists {
		t.Fatalf("after unbinding: %+v", p)
	}
}

func TestDeleteProjectDeletesItsModulesAndItems(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	other := must(s.CreateProject("另一个"))
	m := must(s.CreateModule(p.ID, "武器系统"))
	must(s.CreateItem(NewItem{ProjectID: p.ID, ModuleID: m.ID, Title: "一"}))
	must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "二"}))
	kept := must(s.CreateItem(NewItem{ProjectID: other.ID, Title: "别的项目的"}))

	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Project(p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted project: %v", err)
	}
	var modules, items int
	s.db.QueryRow(`SELECT COUNT(*) FROM modules WHERE project_id = ?`, p.ID).Scan(&modules)
	s.db.QueryRow(`SELECT COUNT(*) FROM items WHERE project_id = ?`, p.ID).Scan(&items)
	if modules != 0 || items != 0 {
		t.Fatalf("left %d modules and %d items", modules, items)
	}
	must(s.Item(kept.ID))
	if err := s.DeleteProject(p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleting twice: %v", err)
	}
}

func TestProjectCounts(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	a := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "一"}))
	b := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "二"}))
	must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "三"}))
	must(s.SetItemStatus(a.ID, StatusDoing))
	must(s.SetItemStatus(b.ID, StatusDone))
	ps := must(s.Projects())
	if ps[0].Counts != (Counts{Todo: 1, Doing: 1, Done: 1}) {
		t.Fatalf("counts = %+v", ps[0].Counts)
	}
}

func TestReorderProjects(t *testing.T) {
	s, _ := newStore(t)
	a := must(s.CreateProject("A"))
	b := must(s.CreateProject("B"))
	c := must(s.CreateProject("C"))
	d := must(s.CreateProject("D"))
	// A partial order with an unknown id and a repeat: the listed ones go
	// first, the others keep their order after them.
	if err := s.ReorderProjects([]int64{c.ID, 4242, a.ID, c.ID}); err != nil {
		t.Fatal(err)
	}
	names := func() string {
		var out []string
		for _, p := range userProjects(t, s) {
			out = append(out, p.Name)
		}
		return strings.Join(out, "")
	}
	if got := names(); got != "CABD" {
		t.Fatalf("order = %s, want CABD", got)
	}
	if err := s.ReorderProjects([]int64{d.ID, b.ID, a.ID, c.ID}); err != nil {
		t.Fatal(err)
	}
	if got := names(); got != "DBAC" {
		t.Fatalf("order = %s, want DBAC", got)
	}
	// A new project goes last.
	must(s.CreateProject("E"))
	if got := names(); got != "DBACE" {
		t.Fatalf("order = %s, want DBACE", got)
	}
}

// TestProjectStage: a new project is 立项中 unless the draft says, the
// stage moves by hand with its time, staying put leaves the time, and
// editing without a stage leaves it.
func TestProjectStage(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	if p.Stage != StagePlanning || p.StageAt != p.CreatedAt {
		t.Fatalf("new project = %+v", p)
	}
	live := must(s.AddProject(ProjectDraft{Name: "官网", Stage: StageLive}, ""))
	if live.Stage != StageLive || live.StageAt == 0 {
		t.Fatalf("drafted = %+v", live)
	}

	// Any direction, any step.
	moved := must(s.SetProjectStage(p.ID, StageTesting))
	if moved.Stage != StageTesting || moved.StageAt <= p.StageAt || moved.UpdatedAt != moved.StageAt {
		t.Fatalf("moved = %+v", moved)
	}
	if again := must(s.SetProjectStage(p.ID, StageTesting)); again.StageAt != moved.StageAt || again.UpdatedAt != moved.UpdatedAt {
		t.Fatalf("set to the same stage = %+v, was %+v", again, moved)
	}
	back := must(s.SetProjectStage(p.ID, StagePlanning))
	if back.Stage != StagePlanning || back.StageAt <= moved.StageAt {
		t.Fatalf("moved back = %+v", back)
	}

	// Editing: no stage leaves it, another moves it, the same keeps the time.
	kept := must(s.EditProject(p.ID, ProjectDraft{Name: "规则恐怖 2"}, ""))
	if kept.Stage != StagePlanning || kept.StageAt != back.StageAt {
		t.Fatalf("edited without a stage = %+v", kept)
	}
	done := must(s.EditProject(p.ID, ProjectDraft{Name: "规则恐怖 2", Stage: StageFinished}, ""))
	if done.Stage != StageFinished || done.StageAt <= kept.StageAt {
		t.Fatalf("edited to finished = %+v", done)
	}
	if same := must(s.EditProject(p.ID, ProjectDraft{Name: "规则恐怖", Stage: StageFinished}, "")); same.StageAt != done.StageAt {
		t.Fatalf("edited to the same stage = %+v", same)
	}

	_, err := s.SetProjectStage(p.ID, "archived")
	wantUserErr(t, err, "未知的阶段")
	_, err = s.SetProjectStage(p.ID, "")
	wantUserErr(t, err, "未知的阶段")
	_, err = s.AddProject(ProjectDraft{Name: "C", Stage: "archived"}, "")
	wantUserErr(t, err, "未知的阶段")
	_, err = s.EditProject(p.ID, ProjectDraft{Name: "规则恐怖", Stage: "archived"}, "")
	wantUserErr(t, err, "未知的阶段")
	if _, err := s.SetProjectStage(9999, StageLive); !errors.Is(err, ErrNotFound) {
		t.Fatalf("staging a missing project: %v", err)
	}
	if _, err := s.SetProjectStage(9999, StagePlanning); !errors.Is(err, ErrNotFound) {
		t.Fatalf("staging a missing project: %v", err)
	}
}

// TestOpenUpgradesVersion7 opens a database of version 7: its projects are
// 开发中, since they were made, and keep what they hold.
func TestOpenUpgradesVersion7(t *testing.T) {
	path := filepath.Join(t.TempDir(), "atlas.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range append(migrations[:7:7],
		`PRAGMA user_version = 7`,
		`INSERT INTO projects (id, name, sort_order, created_at, updated_at) VALUES (1, '规则恐怖', 1, 1000, 5000), (2, '官网', 2, 2000, 2000)`,
		`INSERT INTO items (id, project_id, type, status, title, sort_order, created_at, updated_at) VALUES (1, 2, 'bug', 'doing', 'A', 1, 1, 1)`,
	) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s := must(Open(path))
	defer s.Close()
	if v := must(s.Version()); v != schemaVersion {
		t.Fatalf("version = %d, want %d", v, schemaVersion)
	}
	projects := userProjects(t, s)
	if len(projects) != 2 {
		t.Fatalf("projects = %+v", projects)
	}
	for _, p := range projects {
		if p.Stage != StageDeveloping || p.StageAt != p.CreatedAt || p.UpdatedAt < p.CreatedAt {
			t.Fatalf("upgraded project = %+v", p)
		}
	}
	if projects[0].UpdatedAt != 5000 || projects[1].Counts.Doing != 1 {
		t.Fatalf("projects = %+v", projects)
	}
	// The column takes only the five stages.
	if _, err := s.db.Exec(`UPDATE projects SET stage = 'archived' WHERE id = 1`); err == nil {
		t.Fatal("stored an unknown stage")
	}
}

// TestStageHistory: a new project starts its history; each move to another
// stage adds a step, from the bar or the dialog; staying adds none; the
// overview carries it; deleting the project deletes it.
func TestStageHistory(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	steps := func() []StageStep { return must(s.StageHistory(p.ID)) }
	if got := steps(); len(got) != 1 || got[0] != (StageStep{StagePlanning, p.StageAt}) {
		t.Fatalf("new project history = %+v", got)
	}
	dev := must(s.SetProjectStage(p.ID, StageDeveloping))
	must(s.SetProjectStage(p.ID, StageDeveloping))
	must(s.EditProject(p.ID, ProjectDraft{Name: "规则恐怖"}, ""))
	test := must(s.EditProject(p.ID, ProjectDraft{Name: "规则恐怖", Stage: StageTesting}, ""))
	must(s.EditProject(p.ID, ProjectDraft{Name: "规则恐怖", Stage: StageTesting}, ""))
	back := must(s.SetProjectStage(p.ID, StageDeveloping))
	want := []StageStep{{StagePlanning, p.StageAt}, {StageDeveloping, dev.StageAt}, {StageTesting, test.StageAt}, {StageDeveloping, back.StageAt}}
	if got := steps(); !slices.Equal(got, want) {
		t.Fatalf("history = %+v, want %+v", got, want)
	}
	if o := must(s.Overview(p.ID)); !slices.Equal(o.Stages, want) {
		t.Fatalf("overview stages = %+v", o.Stages)
	}
	// A project of its own: its history only.
	other := must(s.AddProject(ProjectDraft{Name: "官网", Stage: StageLive}, ""))
	if got := must(s.StageHistory(other.ID)); len(got) != 1 || got[0].Stage != StageLive {
		t.Fatalf("other history = %+v", got)
	}

	must(struct{}{}, s.DeleteProject(p.ID))
	var left int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM project_stages WHERE project_id = ?`, p.ID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("history left after delete: %d, %v", left, err)
	}
}

// TestOpenUpgradesVersion8 opens a database of version 8: each project's
// history starts from the stage it is at.
func TestOpenUpgradesVersion8(t *testing.T) {
	path := filepath.Join(t.TempDir(), "atlas.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range append(migrations[:8:8],
		`PRAGMA user_version = 8`,
		`INSERT INTO projects (id, name, stage, stage_at, sort_order, created_at, updated_at) VALUES (1, '规则恐怖', 'testing', 3000, 1, 1000, 3000), (2, '官网', 'developing', 2000, 2, 2000, 2000)`,
	) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s := must(Open(path))
	defer s.Close()
	if v := must(s.Version()); v != schemaVersion {
		t.Fatalf("version = %d, want %d", v, schemaVersion)
	}
	if got := must(s.StageHistory(1)); !slices.Equal(got, []StageStep{{StageTesting, 3000}}) {
		t.Fatalf("history of 1 = %+v", got)
	}
	if got := must(s.StageHistory(2)); !slices.Equal(got, []StageStep{{StageDeveloping, 2000}}) {
		t.Fatalf("history of 2 = %+v", got)
	}
}

// TestOpenUpgradesVersion9: building projects and project_stages anew for
// 搁置中 keeps every row of every table, every column and index, and the
// references: deleting a project still deletes its modules, items and
// trash; a project then goes to paused and its history says so.
func TestOpenUpgradesVersion9(t *testing.T) {
	path := filepath.Join(t.TempDir(), "atlas.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	for _, q := range append(migrations[:9:9],
		`PRAGMA user_version = 9`,
		`INSERT INTO orgs (id, name, created_at) VALUES (2, 'IndieArk', 1000)`,
		`INSERT INTO projects (id, name, description, folder_path, sort_order, created_at, updated_at, icon, detected_icon, org_id, stage, stage_at)
			VALUES (1, '规则恐怖', '说明', 'C:/game', 1, 1000, 3000, 'lucide:Gamepad2', 'image:a.png', 1, 'testing', 3000),
			(2, '后台', '', '', 2, 2000, 2000, '', '', 2, 'finished', 2500)`,
		`INSERT INTO project_stages (project_id, stage, at) VALUES (1, 'developing', 1000), (1, 'testing', 3000), (2, 'finished', 2500)`,
		`INSERT INTO modules (id, project_id, name, sort_order, created_at, icon) VALUES (1, 1, '武器', 1, 1000, '')`,
		`INSERT INTO items (id, project_id, module_id, type, status, title, sort_order, created_at, updated_at, parent_id)
			VALUES (1, 1, 1, 'bug', 'doing', '父', 1, 1000, 1000, NULL), (2, 1, NULL, 'improve', 'todo', '子', 2, 1000, 1000, 1),
			(3, 2, NULL, 'feature', 'done', '别的', 1, 1000, 1000, NULL)`,
		`INSERT INTO item_deps (from_id, to_id, created_at) VALUES (1, 2, 1000)`,
		`INSERT INTO item_canvas (item_id, x, y) VALUES (1, 10, 20)`,
		`INSERT INTO trash (batch, deleted_at, item_id, project_id, place, type, status, title, note, deeplink, auto_title, created_at, updated_at)
			VALUES (1, 4000, 9, 1, 0, 'bug', 'todo', '删掉的', '', '', 0, 1000, 1000)`,
	) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	shape := func(db *sql.DB) map[string]string {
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
	before := shape(db)
	db.Close()

	s := must(Open(path))
	defer s.Close()
	if v := must(s.Version()); v != schemaVersion {
		t.Fatalf("version = %d, want %d", v, schemaVersion)
	}
	after := shape(s.db)
	// Open marks settings once, past the migrations. Migration 10, past
	// this one, gives projects a kind, the chores of the two organizations
	// and their indexes (see TestOpenUpgradesVersion10).
	delete(before, "settings")
	delete(after, "settings")
	delete(before, "projects")
	if got := after["projects"]; !strings.HasSuffix(got, ",kind rows 4") {
		t.Fatalf("projects after = %s", got)
	}
	delete(after, "projects")
	delete(after, "projects_by_name")
	delete(after, "projects_chores")
	// Migration 11 adds scheduled_at and reminded_at to items and trash,
	// plus items_by_scheduled; migration 14 adds repeat_rule to both, the
	// rounds to the trash and the table of rounds.
	if got := after["items"]; !strings.HasSuffix(got, ",scheduled_at,reminded_at,repeat_rule rows 3") {
		t.Fatalf("items after = %s", got)
	}
	if got := after["trash"]; !strings.HasSuffix(got, ",scheduled_at,reminded_at,repeat_rule,rounds rows 1") {
		t.Fatalf("trash after = %s", got)
	}
	delete(before, "items")
	delete(after, "items")
	delete(after, "items_by_scheduled")
	delete(before, "trash")
	delete(after, "trash")
	// Migration 12 adds the table of AI changes (TestOpenUpgradesVersion12).
	delete(after, "ai_changes")
	delete(after, "ai_changes_by_at")
	delete(after, "ai_changes_by_target")
	delete(after, "ai_changes_by_session")
	// Migration 13 adds the conversation to it (TestOpenUpgradesVersion13).
	delete(after, "ai_changes_by_agent_session")
	delete(after, "item_rounds")
	delete(after, "item_rounds_by_item")
	delete(after, "items_recurring") // migration 15
	if !maps.Equal(before, after) {
		t.Fatalf("shape before %v, after %v", before, after)
	}
	if p := must(s.Project(1)); p.Name != "规则恐怖" || p.Description != "说明" || p.Icon != "lucide:Gamepad2" || p.Stage != StageTesting || p.StageAt != 3000 {
		t.Fatalf("project 1 = %+v", p)
	}
	var on int
	if err := s.db.QueryRow(`PRAGMA foreign_keys`).Scan(&on); err != nil || on != 1 {
		t.Fatalf("foreign keys = %d, %v", on, err)
	}
	if rows := must(s.db.Query(`PRAGMA foreign_key_check`)); rows.Next() {
		rows.Close()
		t.Fatal("a reference broke")
	} else {
		rows.Close()
	}

	if _, err := s.SetProjectStage(1, StagePaused); err != nil {
		t.Fatal(err)
	}
	if got := must(s.StageHistory(1)); len(got) != 3 || got[2].Stage != StagePaused {
		t.Fatalf("history = %+v", got)
	}
	if err := s.DeleteProject(1); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`SELECT COUNT(*) FROM modules WHERE project_id = 1`,
		`SELECT COUNT(*) FROM items WHERE project_id = 1`,
		`SELECT COUNT(*) FROM trash WHERE project_id = 1`,
		`SELECT COUNT(*) FROM project_stages WHERE project_id = 1`,
		`SELECT COUNT(*) FROM item_deps WHERE from_id IN (1, 2)`,
		`SELECT COUNT(*) FROM item_canvas WHERE item_id = 1`,
	} {
		var n int
		if err := s.db.QueryRow(q).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d rows of the deleted project left, %v", q, n, err)
		}
	}
	if got := must(s.Items(2)); len(got) != 1 {
		t.Fatalf("the other project lost its items: %+v", got)
	}
}
