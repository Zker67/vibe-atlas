package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Counts are how many items are in each status.
type Counts struct {
	Todo      int `json:"todo"`
	Doing     int `json:"doing"`
	Scheduled int `json:"scheduled"`
	Done      int `json:"done"`
}

// ProjectStage is how far a project has come. The user moves projects
// between the stages by hand, in any direction; it holds nothing back.
type ProjectStage string

// The stages of projects.
const (
	StagePlanning   ProjectStage = "planning"   // 立项中
	StageDeveloping ProjectStage = "developing" // 开发中
	StageTesting    ProjectStage = "testing"    // 测试中
	StageLive       ProjectStage = "live"       // 上线中
	StagePaused     ProjectStage = "paused"     // 搁置中
	StageFinished   ProjectStage = "finished"   // 完结
)

// StageStep is a stage a project came to, and when.
type StageStep struct {
	Stage ProjectStage `json:"stage"`
	At    int64        `json:"at"`
}

// logStage records that the project came to stage at at.
func logStage(tx *sql.Tx, id int64, stage ProjectStage, at int64) error {
	_, err := tx.Exec(`INSERT INTO project_stages (project_id, stage, at) VALUES (?, ?, ?)`, id, stage, at)
	return err
}

// StageHistory returns the stages the project came to, the first first.
func (s *Store) StageHistory(id int64) ([]StageStep, error) {
	rows, err := s.conn().Query(`SELECT stage, at FROM project_stages WHERE project_id = ? ORDER BY at, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	steps := []StageStep{}
	for rows.Next() {
		var st StageStep
		if err := rows.Scan(&st.Stage, &st.At); err != nil {
			return nil, err
		}
		steps = append(steps, st)
	}
	return steps, rows.Err()
}

func (st ProjectStage) valid() bool {
	switch st {
	case StagePlanning, StageDeveloping, StageTesting, StageLive, StagePaused, StageFinished:
		return true
	}
	return false
}

// ProjectKind tells the projects the user adds from the chores of an
// organization.
type ProjectKind string

// The kinds of projects.
const (
	KindProject ProjectKind = "project"
	// KindChores is 杂务: the one place of an organization for what belongs
	// to no project, such as a program to install or a technique to try.
	// Every organization has one, which cannot be deleted or moved; it has
	// no stage (its stage column only holds a value) and no folder.
	KindChores ProjectKind = "chores"
)

// ChoresName is the name the chores of an organization start with.
const ChoresName = "杂务"

// Project is a whole project, such as a game, with its modules and items.
type Project struct {
	ID int64 `json:"id"`
	// Name is unique among projects of the kind project, ignoring the case
	// of Latin letters; the chores' differs from those of its organization.
	Name string `json:"name"`
	// Description is the project's notes, in Markdown.
	Description string `json:"description"`
	// FolderPath is the local folder the project is bound to, or "".
	FolderPath string `json:"folderPath"`
	// FolderExists tells whether FolderPath is a folder that exists now.
	FolderExists bool `json:"folderExists"`
	// Icon is the icon the user chose (see checkIcon), or "" for 自动: the
	// one found in the folder, else the default.
	Icon string `json:"icon"`
	// DetectedIcon is the project's own icon found in its folder, an
	// "image:<name>" picture, or "".
	DetectedIcon string `json:"detectedIcon"`
	// OrgID is the organization the project is in.
	OrgID int64 `json:"orgId"`
	// Kind is project, or chores for the organization's 杂务.
	Kind  ProjectKind  `json:"kind"`
	Stage ProjectStage `json:"stage"`
	// StageAt is when the project came to its stage.
	StageAt   int64 `json:"stageAt"`
	SortOrder int64 `json:"sortOrder"`
	CreatedAt int64 `json:"createdAt"`
	UpdatedAt int64 `json:"updatedAt"`
	// Counts are the project's items in each status.
	Counts Counts `json:"counts"`
	// AIChange is the change an AI app made through MCP when it is the
	// project's last one, or nil.
	AIChange *AIChange `json:"aiChange,omitempty"`
}

const projectColumns = `p.id, p.name, p.description, p.folder_path, p.icon, p.detected_icon, p.org_id, p.kind, p.stage, p.stage_at, p.sort_order, p.created_at, p.updated_at,
	COALESCE(SUM(i.status = 'todo'), 0), COALESCE(SUM(i.status = 'doing'), 0), COALESCE(SUM(i.status = 'scheduled'), 0), COALESCE(SUM(i.status = 'done'), 0), ` + projectAIChange

type scanner interface{ Scan(dest ...any) error }

func scanProject(row scanner) (Project, error) {
	var p Project
	var change sql.NullString
	err := row.Scan(&p.ID, &p.Name, &p.Description, &p.FolderPath, &p.Icon, &p.DetectedIcon, &p.OrgID, &p.Kind, &p.Stage, &p.StageAt, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt,
		&p.Counts.Todo, &p.Counts.Doing, &p.Counts.Scheduled, &p.Counts.Done, &change)
	if err != nil {
		return p, err
	}
	p.AIChange = decodeAIChange(change)
	p.FolderExists = folderExists(p.FolderPath)
	return p, nil
}

func folderExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// Projects returns every project in the user's order, then the chores of
// each organization.
func (s *Store) Projects() ([]Project, error) {
	rows, err := s.conn().Query(`SELECT ` + projectColumns + `
		FROM projects p LEFT JOIN items i ON i.project_id = p.id
		GROUP BY p.id ORDER BY p.kind = 'chores', p.sort_order, p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

// Project returns the project with id.
func (s *Store) Project(id int64) (Project, error) {
	return projectIn(s.conn(), id)
}

type queryer interface {
	QueryRow(query string, args ...any) *sql.Row
}

func projectIn(q queryer, id int64) (Project, error) {
	p, err := scanProject(q.QueryRow(`SELECT `+projectColumns+`
		FROM projects p LEFT JOIN items i ON i.project_id = p.id
		WHERE p.id = ? GROUP BY p.id`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// projectNameFree fails when the name of a project of kind, other than
// except, in organization orgID, is taken. The names of projects are
// unique among all organizations: when the other one is in another
// organization than orgID, the error says which. Neither may have the name
// of the chores of their organization; the chores' only differs from
// those of its own.
func projectNameFree(tx *sql.Tx, name string, except, orgID int64, kind ProjectKind) error {
	if kind == KindChores {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM projects WHERE org_id = ? AND name = ? AND id != ?`, orgID, name, except).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return userErr("这个组织里已经有叫「%s」的项目了", name)
		}
		return nil
	}
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM projects WHERE org_id = ? AND name = ? AND kind = 'chores'`, orgID, name).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return userErr("这个组织的杂务已经叫「%s」了", name)
	}
	var org int64
	var orgName string
	err := tx.QueryRow(`SELECT p.org_id, COALESCE(o.name, '') FROM projects p LEFT JOIN orgs o ON o.id = p.org_id
		WHERE p.name = ? AND p.id != ? AND p.kind = 'project'`, name, except).Scan(&org, &orgName)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if org != orgID && orgName != "" {
		return userErr("组织「%s」里已经有叫「%s」的项目了", orgName, name)
	}
	return userErr("已经有叫「%s」的项目了", name)
}

// CreateProject adds a project named name at the end of the list, in 个人.
func (s *Store) CreateProject(name string) (Project, error) {
	return s.AddProject(ProjectDraft{Name: name}, "")
}

// ProjectDraft is what the user fills in to add or edit a project.
type ProjectDraft struct {
	// Name may be left empty when FolderPath is set: the folder's name is
	// taken.
	Name string `json:"name"`
	// FolderPath is an absolute path, or "" for no folder.
	FolderPath string `json:"folderPath"`
	// Icon is as Project.Icon: "" for 自动.
	Icon string `json:"icon"`
	// OrgID is the organization a new project goes to, 0 for 个人.
	// EditProject leaves the organization alone: see SetProjectOrg.
	OrgID int64 `json:"orgId"`
	// Stage is the project's stage: "" for 立项中 when adding, and for
	// leaving it as it is when editing.
	Stage ProjectStage `json:"stage"`
}

// clean checks the draft and fills in the name from the folder.
func (d ProjectDraft) clean() (ProjectDraft, error) {
	if d.FolderPath != "" {
		if !filepath.IsAbs(d.FolderPath) {
			return d, userErr("文件夹路径需要是完整路径")
		}
		d.FolderPath = filepath.Clean(d.FolderPath)
		if strings.TrimSpace(d.Name) == "" {
			d.Name = FolderName(d.FolderPath)
		}
	}
	name, err := cleanLine(d.Name, "项目名称", maxProjectName)
	if err != nil {
		return d, err
	}
	d.Name = name
	if err := checkIcon(d.Icon); err != nil {
		return d, err
	}
	if d.Stage != "" && !d.Stage.valid() {
		return d, userErr("未知的阶段：%s", d.Stage)
	}
	return d, nil
}

// FolderName is the last part of path, or "" for the root of a drive. It
// is cut to the longest name a project may have.
func FolderName(path string) string {
	base := filepath.Base(path)
	if base == "." || strings.Trim(base, `/\`) == "" || base == filepath.VolumeName(path) {
		return ""
	}
	if r := []rune(base); len(r) > maxProjectName {
		base = string(r[:maxProjectName])
	}
	return base
}

// AddProject adds a project at the end of the list, with the icon detected
// in its folder, or "".
func (s *Store) AddProject(d ProjectDraft, detected string) (Project, error) {
	d, err := d.clean()
	if err != nil {
		return Project{}, err
	}
	if err := checkDetected(detected); err != nil {
		return Project{}, err
	}
	org := d.OrgID
	if org == 0 {
		org = PersonalOrg
	}
	stage := d.Stage
	if stage == "" {
		stage = StagePlanning
	}
	var p Project
	err = s.inTx(func(tx *sql.Tx) error {
		if _, err := orgIn(tx, org); err != nil {
			return err
		}
		if err := projectNameFree(tx, d.Name, 0, org, KindProject); err != nil {
			return err
		}
		now := s.millis()
		res, err := tx.Exec(`INSERT INTO projects (name, folder_path, icon, detected_icon, org_id, stage, stage_at, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM projects), ?, ?)`,
			d.Name, d.FolderPath, d.Icon, detected, org, stage, now, now, now)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := logStage(tx, id, stage, now); err != nil {
			return err
		}
		p, err = projectIn(tx, id)
		return err
	})
	return p, err
}

// EditProject replaces the name, folder and icon of the project with id,
// and the icon detected in its folder; and its stage, when the draft has
// one. The chores take neither a folder nor another stage.
func (s *Store) EditProject(id int64, d ProjectDraft, detected string) (Project, error) {
	d, err := d.clean()
	if err != nil {
		return Project{}, err
	}
	if err := checkDetected(detected); err != nil {
		return Project{}, err
	}
	var p Project
	err = s.inTx(func(tx *sql.Tx) error {
		cur, err := projectIn(tx, id)
		if err != nil {
			return err
		}
		if cur.Kind == KindChores {
			if d.FolderPath != "" {
				return errChoresFolder
			}
			if d.Stage != "" && d.Stage != cur.Stage {
				return errChoresStage
			}
		}
		if err := projectNameFree(tx, d.Name, id, cur.OrgID, cur.Kind); err != nil {
			return err
		}
		now := s.millis()
		if _, err := tx.Exec(`UPDATE projects SET name = ?, folder_path = ?, icon = ?, detected_icon = ?, updated_at = ?
			WHERE id = ?`, d.Name, d.FolderPath, d.Icon, detected, now, id); err != nil {
			return err
		}
		if d.Stage != "" && d.Stage != cur.Stage {
			if _, err := tx.Exec(`UPDATE projects SET stage = ?, stage_at = ? WHERE id = ?`, d.Stage, now, id); err != nil {
				return err
			}
			if err := logStage(tx, id, d.Stage, now); err != nil {
				return err
			}
		}
		p, err = projectIn(tx, id)
		return err
	})
	return p, err
}

// SetProjectStage moves the project to stage, from now on. Set to the
// stage it is at, it is left as it was.
func (s *Store) SetProjectStage(id int64, stage ProjectStage) (Project, error) {
	if !stage.valid() {
		return Project{}, userErr("未知的阶段：%s", stage)
	}
	var p Project
	err := s.inTx(func(tx *sql.Tx) error {
		if err := notChores(tx, id, errChoresStage); err != nil {
			return err
		}
		now := s.millis()
		res, err := tx.Exec(`UPDATE projects SET stage = ?1, stage_at = ?2, updated_at = ?2 WHERE id = ?3 AND stage != ?1`, stage, now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			// The same stage, or no such project.
			if _, err := projectIn(tx, id); err != nil {
				return err
			}
		} else if err := logStage(tx, id, stage, now); err != nil {
			return err
		}
		p, err = projectIn(tx, id)
		return err
	})
	return p, err
}

// SetProjectIcon sets the icon the user chose for the project, "" for 自动.
func (s *Store) SetProjectIcon(id int64, icon string) (Project, error) {
	if err := checkIcon(icon); err != nil {
		return Project{}, err
	}
	return s.updateProject(id, `UPDATE projects SET icon = ?, updated_at = ? WHERE id = ?`, icon)
}

// SetProjectDetectedIcon records the icon found in the project's folder,
// or "" for none. It leaves updated_at alone: the user changed nothing.
func (s *Store) SetProjectDetectedIcon(id int64, icon string) (Project, error) {
	if err := checkDetected(icon); err != nil {
		return Project{}, err
	}
	var p Project
	err := s.inTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE projects SET detected_icon = ? WHERE id = ?`, icon, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		p, err = projectIn(tx, id)
		return err
	})
	return p, err
}

// RenameProject renames the project with id.
func (s *Store) RenameProject(id int64, name string) (Project, error) {
	name, err := cleanLine(name, "项目名称", maxProjectName)
	if err != nil {
		return Project{}, err
	}
	var p Project
	err = s.inTx(func(tx *sql.Tx) error {
		cur, err := projectIn(tx, id)
		if err != nil {
			return err
		}
		if err := projectNameFree(tx, name, id, cur.OrgID, cur.Kind); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE projects SET name = ?, updated_at = ? WHERE id = ?`, name, s.millis(), id); err != nil {
			return err
		}
		p, err = projectIn(tx, id)
		return err
	})
	return p, err
}

// SetProjectDescription replaces the project's notes.
func (s *Store) SetProjectDescription(id int64, description string) (Project, error) {
	if err := checkText(description, "项目说明"); err != nil {
		return Project{}, err
	}
	return s.updateProject(id, `UPDATE projects SET description = ?, updated_at = ? WHERE id = ?`, description)
}

// SetProjectFolder binds the project to the local folder at path, an
// absolute path, or unbinds it when path is "".
func (s *Store) SetProjectFolder(id int64, path string) (Project, error) {
	if path != "" {
		if !filepath.IsAbs(path) {
			return Project{}, userErr("文件夹路径需要是完整路径")
		}
		path = filepath.Clean(path)
		if err := notChores(s.conn(), id, errChoresFolder); err != nil {
			return Project{}, err
		}
	}
	// The icon found in the old folder is not the new one's.
	return s.updateProject(id, `UPDATE projects SET
		detected_icon = CASE WHEN folder_path = ?1 THEN detected_icon ELSE '' END,
		folder_path = ?1, updated_at = ?2 WHERE id = ?3`, path)
}

func (s *Store) updateProject(id int64, query string, value string) (Project, error) {
	var p Project
	err := s.inTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(query, value, s.millis(), id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		p, err = projectIn(tx, id)
		return err
	})
	return p, err
}

// DeleteProject deletes the project with its modules and items. The
// chores cannot be deleted.
func (s *Store) DeleteProject(id int64) error {
	return s.inTx(func(tx *sql.Tx) error {
		if err := notChores(tx, id, userErr("杂务不能删除")); err != nil {
			return err
		}
		res, err := tx.Exec(`DELETE FROM projects WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ReorderProjects puts the projects in the order of ids. Projects missing
// from ids keep their order after those listed; unknown ids, and those of
// chores, which keep their place, are ignored.
func (s *Store) ReorderProjects(ids []int64) error {
	return s.inTx(func(tx *sql.Tx) error {
		current, err := idsIn(tx, `SELECT id FROM projects WHERE kind = 'project' ORDER BY sort_order, id`)
		if err != nil {
			return err
		}
		return renumber(tx, `UPDATE projects SET sort_order = ? WHERE id = ?`, reorder(current, ids))
	})
}

// What the chores do not take.
var (
	errChoresFolder = userErr("杂务不能绑定文件夹")
	errChoresStage  = userErr("杂务没有阶段")
)

// notChores returns refusal when the project with id is the chores of its
// organization, and ErrNotFound when there is none.
func notChores(q queryer, id int64, refusal error) error {
	var kind ProjectKind
	err := q.QueryRow(`SELECT kind FROM projects WHERE id = ?`, id).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if kind == KindChores {
		return refusal
	}
	return nil
}

// idsIn returns the ids a query selects, read to the end so that the one
// connection is free for the next statement.
func idsIn(tx *sql.Tx, query string, args ...any) ([]int64, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// reorder returns current with the ids of wanted first, in their order,
// then the others of current in theirs.
func reorder(current, wanted []int64) []int64 {
	known := make(map[int64]bool, len(current))
	for _, id := range current {
		known[id] = true
	}
	out := make([]int64, 0, len(current))
	placed := make(map[int64]bool, len(current))
	for _, id := range wanted {
		if known[id] && !placed[id] {
			out = append(out, id)
			placed[id] = true
		}
	}
	for _, id := range current {
		if !placed[id] {
			out = append(out, id)
		}
	}
	return out
}

// renumber gives ids the sort orders 1, 2, 3… in their order.
func renumber(tx *sql.Tx, query string, ids []int64) error {
	stmt, err := tx.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, id := range ids {
		if _, err := stmt.Exec(i+1, id); err != nil {
			return err
		}
	}
	return nil
}
