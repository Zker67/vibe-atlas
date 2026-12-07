package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

// TestNewOrgsHaveChores: a new database has the chores of 个人, a new
// organization gets its own, both named 杂务, with no stage history.
func TestNewOrgsHaveChores(t *testing.T) {
	s, _ := newStore(t)
	mine := chores(t, s, PersonalOrg)
	if mine.Name != ChoresName || mine.Kind != KindChores || mine.FolderPath != "" || mine.Icon != "" {
		t.Fatalf("chores of 个人 = %+v", mine)
	}
	work := must(s.CreateOrg(OrgDraft{Name: "IndieArk"}))
	theirs := chores(t, s, work.ID)
	if theirs.Name != ChoresName || theirs.ID == mine.ID {
		t.Fatalf("chores of IndieArk = %+v", theirs)
	}
	if got := must(s.StageHistory(theirs.ID)); len(got) != 0 {
		t.Fatalf("chores have a stage history: %+v", got)
	}
	// Items, modules and the description work as in any project.
	m := must(s.CreateModule(mine.ID, "装软件"))
	it := must(s.CreateItem(NewItem{ProjectID: mine.ID, ModuleID: m.ID, Title: "装 Godot"}))
	must(s.SetProjectDescription(mine.ID, "不属于任何项目的事"))
	if got := chores(t, s, PersonalOrg); got.Counts.Todo != 1 || got.Description != "不属于任何项目的事" {
		t.Fatalf("chores = %+v", got)
	}
	// An item moves out to a project and back.
	p := must(s.CreateProject("规则恐怖"))
	must(s.MoveItemToProject(it.ID, p.ID))
	if got := must(s.MoveItemToProject(it.ID, mine.ID)); got.ProjectID != mine.ID {
		t.Fatalf("moved back = %+v", got)
	}
}

// TestChoresNames: projects keep unique names among all organizations; the
// chores only differ from the projects of their own.
func TestChoresNames(t *testing.T) {
	s, _ := newStore(t)
	mine := chores(t, s, PersonalOrg)
	work := must(s.CreateOrg(OrgDraft{Name: "IndieArk"}))
	theirs := chores(t, s, work.ID)
	game := must(s.CreateProject("规则恐怖"))
	site := must(s.AddProject(ProjectDraft{Name: "官网", OrgID: work.ID}, ""))

	// A project may not take the name of the chores of its organization.
	_, err := s.CreateProject("杂务")
	wantUserErr(t, err, "这个组织的杂务已经叫「杂务」了")
	_, err = s.RenameProject(game.ID, "杂务")
	wantUserErr(t, err, "这个组织的杂务已经叫「杂务」了")
	_, err = s.EditProject(site.ID, ProjectDraft{Name: "杂务"}, "")
	wantUserErr(t, err, "这个组织的杂务已经叫「杂务」了")

	// The chores may not take the name of a project of their organization,
	// but may that of another's.
	_, err = s.RenameProject(mine.ID, "规则恐怖")
	wantUserErr(t, err, "这个组织里已经有叫「规则恐怖」的项目了")
	if got := must(s.RenameProject(mine.ID, "官网")); got.Name != "官网" {
		t.Fatalf("renamed = %+v", got)
	}
	_, err = s.EditProject(theirs.ID, ProjectDraft{Name: "官网"}, "")
	wantUserErr(t, err, "这个组织里已经有叫「官网」的项目了")
	if got := must(s.EditProject(theirs.ID, ProjectDraft{Name: "零活", Icon: "lucide:Wrench"}, "")); got.Name != "零活" || got.Icon != "lucide:Wrench" {
		t.Fatalf("edited = %+v", got)
	}

	// Renamed, the chores free their old name in their organization.
	free := must(s.CreateProject("杂务"))
	// A project moved to an organization may not take its chores' name.
	must(s.RenameProject(theirs.ID, "杂务"))
	_, err = s.SetProjectOrg(free.ID, work.ID)
	wantUserErr(t, err, "这个组织的杂务已经叫「杂务」了")

	// The table still keeps the names of projects unique, and one chores
	// per organization.
	if _, err := s.db.Exec(`INSERT INTO projects (name, sort_order, created_at, updated_at, org_id) VALUES ('规则恐怖', 9, 1, 1, 2)`); err == nil {
		t.Fatal("stored two projects of one name")
	}
	if _, err := s.db.Exec(`INSERT INTO projects (name, sort_order, created_at, updated_at, org_id, kind) VALUES ('又一个', 9, 1, 1, 1, 'chores')`); err == nil {
		t.Fatal("stored two chores in one organization")
	}
	if _, err := s.db.Exec(`UPDATE projects SET kind = 'other' WHERE id = ?`, game.ID); err == nil {
		t.Fatal("stored an unknown kind")
	}
}

// TestChoresRefusals: the chores cannot be deleted, moved to another
// organization, moved through stages or bound to a folder, nor reordered.
func TestChoresRefusals(t *testing.T) {
	s, _ := newStore(t)
	c := chores(t, s, PersonalOrg)
	work := must(s.CreateOrg(OrgDraft{Name: "IndieArk"}))
	folder := t.TempDir()

	wantUserErr(t, s.DeleteProject(c.ID), "杂务不能删除")
	_, err := s.SetProjectOrg(c.ID, work.ID)
	wantUserErr(t, err, "杂务不能移到别的组织")
	_, err = s.SetProjectStage(c.ID, StageFinished)
	wantUserErr(t, err, "杂务没有阶段")
	_, err = s.SetProjectFolder(c.ID, folder)
	wantUserErr(t, err, "杂务不能绑定文件夹")
	_, err = s.EditProject(c.ID, ProjectDraft{Name: "杂务", FolderPath: folder}, "")
	wantUserErr(t, err, "杂务不能绑定文件夹")
	_, err = s.EditProject(c.ID, ProjectDraft{Name: "杂务", Stage: StageLive}, "")
	wantUserErr(t, err, "杂务没有阶段")
	// What it has already is no change.
	must(s.EditProject(c.ID, ProjectDraft{Name: "杂务", Stage: c.Stage}, ""))
	must(s.SetProjectFolder(c.ID, ""))
	if got := chores(t, s, PersonalOrg); got.Stage != c.Stage || got.FolderPath != "" {
		t.Fatalf("chores = %+v", got)
	}
	// Missing projects are still missing.
	if err := s.DeleteProject(9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete a missing project: %v", err)
	}
	if _, err := s.SetProjectStage(9999, StageLive); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stage of a missing project: %v", err)
	}

	a := must(s.CreateProject("A"))
	b := must(s.CreateProject("B"))
	if err := s.ReorderProjects([]int64{b.ID, c.ID, a.ID}); err != nil {
		t.Fatal(err)
	}
	if got := chores(t, s, PersonalOrg); got.SortOrder != c.SortOrder {
		t.Fatalf("reordering moved the chores: %d → %d", c.SortOrder, got.SortOrder)
	}
	if ps := userProjects(t, s); ps[0].ID != b.ID || ps[1].ID != a.ID {
		t.Fatalf("projects = %+v", ps)
	}
}

// TestDeleteOrgMergesChores: deleting an organization moves what its
// chores hold into those of 个人: modules join those of the same name or
// move along, items keep their sub-items and prerequisites and go after
// those there, without their places on the chart; the trash follows; the
// description goes after 个人's.
func TestDeleteOrgMergesChores(t *testing.T) {
	s, _ := newStore(t)
	mine := chores(t, s, PersonalOrg)
	install := must(s.CreateModule(mine.ID, "装软件"))
	first := must(s.CreateItem(NewItem{ProjectID: mine.ID, Title: "原来的"}))
	must(s.SetProjectDescription(mine.ID, "我的"))

	work := must(s.CreateOrg(OrgDraft{Name: "IndieArk"}))
	theirs := chores(t, s, work.ID)
	same := must(s.CreateModule(theirs.ID, "装软件"))
	try := must(s.CreateModule(theirs.ID, "试技术"))
	a := must(s.CreateItem(NewItem{ProjectID: theirs.ID, ModuleID: same.ID, Title: "A"}))
	a1 := must(s.CreateItem(NewItem{ProjectID: theirs.ID, ParentID: a.ID, ModuleID: same.ID, Title: "A1"}))
	b := must(s.CreateItem(NewItem{ProjectID: theirs.ID, ModuleID: try.ID, Title: "B"}))
	must(s.SetItemStatus(b.ID, StatusDoing))
	gone := must(s.CreateItem(NewItem{ProjectID: theirs.ID, ModuleID: try.ID, Title: "删掉的"}))
	must(s.AddDep(a.ID, b.ID))
	if err := s.SetCanvas(theirs.ID, []CanvasSpot{{ItemID: a.ID, X: 10, Y: 20}, {ItemID: gone.ID, X: 30, Y: 40}}); err != nil {
		t.Fatal(err)
	}
	must(s.TrashItems([]int64{gone.ID}))
	must(s.SetProjectDescription(theirs.ID, "公司的"))
	site := must(s.AddProject(ProjectDraft{Name: "官网", OrgID: work.ID}, ""))

	if n := must(s.DeleteOrg(work.ID)); n != 1 {
		t.Fatalf("moved %d projects, want 1", n)
	}
	if p := must(s.Project(site.ID)); p.OrgID != PersonalOrg {
		t.Fatalf("project in org %d", p.OrgID)
	}
	if _, err := s.Project(theirs.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the chores of the deleted organization: %v", err)
	}
	got := chores(t, s, PersonalOrg)
	if got.ID != mine.ID || got.Description != "我的\n\n公司的" || got.Counts != (Counts{Todo: 3, Doing: 1}) {
		t.Fatalf("chores of 个人 = %+v", got)
	}

	modules := must(s.Modules(mine.ID))
	if len(modules) != 2 || modules[0].ID != install.ID || modules[1].ID != try.ID {
		t.Fatalf("modules = %+v", modules)
	}
	items := map[int64]Item{}
	for _, it := range must(s.Items(mine.ID)) {
		items[it.ID] = it
	}
	if items[a.ID].ModuleID != install.ID || items[a1.ID].ModuleID != install.ID || items[a1.ID].ParentID != a.ID ||
		items[b.ID].ModuleID != try.ID || items[b.ID].Status != StatusDoing {
		t.Fatalf("items = %+v", items)
	}
	// After the item there: the merged ones keep their order, after it.
	top := func(id int64) int64 { return items[id].SortOrder }
	if !(top(first.ID) < top(a.ID) && top(a.ID) < top(b.ID)) {
		t.Fatalf("orders: %d, %d, %d", top(first.ID), top(a.ID), top(b.ID))
	}
	deps := must(s.Deps(mine.ID))
	if len(deps) != 1 || deps[0].FromID != a.ID || deps[0].ToID != b.ID {
		t.Fatalf("deps = %+v", deps)
	}
	if spots := must(s.Canvas(mine.ID)); len(spots) != 0 {
		t.Fatalf("places kept: %+v", spots)
	}

	trash := must(s.Trash())
	if len(trash) != 1 || trash[0].Item.ProjectID != mine.ID {
		t.Fatalf("trash = %+v", trash)
	}
	back := must(s.RestoreTrash([]int64{trash[0].ID}))
	if len(back) != 1 || back[0].ProjectID != mine.ID || back[0].ModuleID != try.ID {
		t.Fatalf("restored = %+v", back)
	}
	if spots := must(s.Canvas(mine.ID)); len(spots) != 0 {
		t.Fatalf("restored a place: %+v", spots)
	}
}

// TestDeleteOrgMergesSameNamedModule: a module named as one of 个人's in
// another case joins it, and the trash follows.
func TestDeleteOrgMergesSameNamedModule(t *testing.T) {
	s, _ := newStore(t)
	mine := chores(t, s, PersonalOrg)
	ui := must(s.CreateModule(mine.ID, "UI"))
	work := must(s.CreateOrg(OrgDraft{Name: "IndieArk"}))
	theirs := chores(t, s, work.ID)
	lower := must(s.CreateModule(theirs.ID, "ui"))
	gone := must(s.CreateItem(NewItem{ProjectID: theirs.ID, ModuleID: lower.ID, Title: "删掉的"}))
	must(s.TrashItems([]int64{gone.ID}))
	must(s.DeleteOrg(work.ID))
	if ms := must(s.Modules(mine.ID)); len(ms) != 1 || ms[0].ID != ui.ID {
		t.Fatalf("modules = %+v", ms)
	}
	trash := must(s.Trash())
	back := must(s.RestoreTrash([]int64{trash[0].ID}))
	if back[0].ModuleID != ui.ID {
		t.Fatalf("restored = %+v", back[0])
	}
}

// TestOpenUpgradesVersion10 opens a database of version 10: every
// organization gets its chores, 杂务 2 where a project has the name; the
// rest stays as it was.
func TestOpenUpgradesVersion10(t *testing.T) {
	path := filepath.Join(t.TempDir(), "atlas.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	for _, q := range append(migrations[:10:10],
		`PRAGMA user_version = 10`,
		`INSERT INTO orgs (id, name, created_at) VALUES (2, 'IndieArk', 1000), (3, '空的', 1000)`,
		`INSERT INTO projects (id, name, description, folder_path, sort_order, created_at, updated_at, icon, detected_icon, org_id, stage, stage_at)
			VALUES (1, '规则恐怖', '说明', 'C:/game', 1, 1000, 3000, 'lucide:Gamepad2', 'image:a.png', 1, 'paused', 3000),
			(2, '杂务', '', '', 2, 2000, 2000, '', '', 2, 'live', 2500)`,
		`INSERT INTO project_stages (project_id, stage, at) VALUES (1, 'paused', 3000), (2, 'live', 2500)`,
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
	db.Close()

	s := must(Open(path))
	defer s.Close()
	if v := must(s.Version()); v != schemaVersion || schemaVersion != 11 {
		t.Fatalf("version = %d, want 11", v)
	}
	if p := must(s.Project(1)); p.Name != "规则恐怖" || p.Description != "说明" || p.FolderPath != "C:/game" || p.Icon != "lucide:Gamepad2" ||
		p.DetectedIcon != "image:a.png" || p.Kind != KindProject || p.Stage != StagePaused || p.StageAt != 3000 || p.Counts != (Counts{Todo: 1, Doing: 1}) {
		t.Fatalf("project 1 = %+v", p)
	}
	if p := must(s.Project(2)); p.Name != "杂务" || p.Kind != KindProject || p.Stage != StageLive || p.Counts.Done != 1 {
		t.Fatalf("project 2 = %+v", p)
	}
	names := map[int64]string{}
	for _, org := range []int64{1, 2, 3} {
		c := chores(t, s, org)
		names[org] = c.Name
		if c.SortOrder != 0 || c.CreatedAt == 0 || c.Counts != (Counts{}) {
			t.Fatalf("chores of %d = %+v", org, c)
		}
	}
	if names[1] != "杂务" || names[2] != "杂务 2" || names[3] != "杂务" {
		t.Fatalf("chores names = %v", names)
	}
	if ps := userProjects(t, s); len(ps) != 2 {
		t.Fatalf("projects = %+v", ps)
	}
	for _, q := range []struct {
		query string
		want  int
	}{
		{`SELECT COUNT(*) FROM modules`, 1},
		{`SELECT COUNT(*) FROM items`, 3},
		{`SELECT COUNT(*) FROM item_deps`, 1},
		{`SELECT COUNT(*) FROM item_canvas`, 1},
		{`SELECT COUNT(*) FROM trash`, 1},
		{`SELECT COUNT(*) FROM project_stages`, 2},
	} {
		var n int
		if err := s.db.QueryRow(q.query).Scan(&n); err != nil || n != q.want {
			t.Fatalf("%s = %d, want %d (%v)", q.query, n, q.want, err)
		}
	}
	var indexes []string
	rows := must(s.db.Query(`SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = 'projects' AND sql IS NOT NULL ORDER BY name`))
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		indexes = append(indexes, name)
	}
	rows.Close()
	if !slices.Equal(indexes, []string{"projects_by_name", "projects_by_org", "projects_chores"}) {
		t.Fatalf("indexes = %v", indexes)
	}
	var on int
	if err := s.db.QueryRow(`PRAGMA foreign_keys`).Scan(&on); err != nil || on != 1 {
		t.Fatalf("foreign keys = %d, %v", on, err)
	}
	// Deleting a project still takes what refers to it along.
	if err := s.DeleteProject(1); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`SELECT COUNT(*) FROM modules WHERE project_id = 1`,
		`SELECT COUNT(*) FROM items WHERE project_id = 1`,
		`SELECT COUNT(*) FROM trash WHERE project_id = 1`,
		`SELECT COUNT(*) FROM project_stages WHERE project_id = 1`,
	} {
		var n int
		if err := s.db.QueryRow(q).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d rows of the deleted project left, %v", q, n, err)
		}
	}
}
