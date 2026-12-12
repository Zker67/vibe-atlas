package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// PersonalOrg is the id of 个人, the organization every database has, which
// projects go to unless the user picks another. It cannot be deleted.
const PersonalOrg int64 = 1

// Org is an organization: the projects of one source, such as the user's
// own or a company's. It only groups projects on this machine; there are
// no members.
type Org struct {
	ID int64 `json:"id"`
	// Name is unique among organizations, ignoring the case of Latin letters.
	Name string `json:"name"`
	// Icon is the icon the user chose (see checkIcon), or "" for the default.
	Icon string `json:"icon"`
	// Personal marks 个人, which cannot be deleted.
	Personal  bool  `json:"personal"`
	CreatedAt int64 `json:"createdAt"`
}

// OrgDraft is what the user fills in to add or edit an organization.
type OrgDraft struct {
	Name string `json:"name"`
	// Icon is as Org.Icon.
	Icon string `json:"icon"`
}

const maxOrgName = 40

func (d OrgDraft) clean() (OrgDraft, error) {
	name, err := cleanLine(d.Name, "组织名称", maxOrgName)
	if err != nil {
		return d, err
	}
	d.Name = name
	if err := checkIcon(d.Icon); err != nil {
		return d, err
	}
	return d, nil
}

const orgColumns = `id, name, icon, created_at`

func scanOrg(row scanner) (Org, error) {
	var o Org
	err := row.Scan(&o.ID, &o.Name, &o.Icon, &o.CreatedAt)
	o.Personal = o.ID == PersonalOrg
	return o, err
}

// Orgs returns every organization: 个人 first, then the others in the order
// they were added.
func (s *Store) Orgs() ([]Org, error) {
	rows, err := s.conn().Query(`SELECT ` + orgColumns + ` FROM orgs ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	orgs := []Org{}
	for rows.Next() {
		o, err := scanOrg(rows)
		if err != nil {
			return nil, err
		}
		orgs = append(orgs, o)
	}
	return orgs, rows.Err()
}

// Org returns the organization with id.
func (s *Store) Org(id int64) (Org, error) {
	return orgIn(s.conn(), id)
}

func orgIn(q queryer, id int64) (Org, error) {
	o, err := scanOrg(q.QueryRow(`SELECT `+orgColumns+` FROM orgs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return o, ErrNotFound
	}
	return o, err
}

func orgNameFree(tx *sql.Tx, name string, except int64) error {
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM orgs WHERE name = ? AND id != ?`, name, except).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return userErr("已经有叫「%s」的组织了", name)
	}
	return nil
}

// CreateOrg adds an organization, after the others, with its chores.
func (s *Store) CreateOrg(d OrgDraft) (Org, error) {
	d, err := d.clean()
	if err != nil {
		return Org{}, err
	}
	var o Org
	err = s.inTx(func(tx *sql.Tx) error {
		if err := orgNameFree(tx, d.Name, 0); err != nil {
			return err
		}
		now := s.millis()
		res, err := tx.Exec(`INSERT INTO orgs (name, icon, created_at) VALUES (?, ?, ?)`, d.Name, d.Icon, now)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO projects (name, org_id, kind, stage, stage_at, sort_order, created_at, updated_at)
			VALUES (?, ?, 'chores', 'developing', ?, 0, ?, ?)`, ChoresName, id, now, now, now); err != nil {
			return err
		}
		o, err = orgIn(tx, id)
		return err
	})
	return o, err
}

// EditOrg replaces the name and icon of the organization with id.
func (s *Store) EditOrg(id int64, d OrgDraft) (Org, error) {
	d, err := d.clean()
	if err != nil {
		return Org{}, err
	}
	var o Org
	err = s.inTx(func(tx *sql.Tx) error {
		if _, err := orgIn(tx, id); err != nil {
			return err
		}
		if err := orgNameFree(tx, d.Name, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE orgs SET name = ?, icon = ? WHERE id = ?`, d.Name, d.Icon, id); err != nil {
			return err
		}
		o, err = orgIn(tx, id)
		return err
	})
	return o, err
}

// DeleteOrg deletes the organization with id. Its projects, with all they
// hold, move to 个人; it returns how many. What its chores hold joins the
// chores of 个人 (see mergeChores). 个人 cannot be deleted.
func (s *Store) DeleteOrg(id int64) (int, error) {
	var moved int
	err := s.inTx(func(tx *sql.Tx) error {
		o, err := orgIn(tx, id)
		if err != nil {
			return err
		}
		if o.Personal {
			return userErr("「%s」是默认的组织，不能删除", o.Name)
		}
		res, err := tx.Exec(`UPDATE projects SET org_id = ? WHERE org_id = ? AND kind = 'project'`, PersonalOrg, id)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		moved = int(n)
		if err := mergeChores(tx, id, PersonalOrg, s.millis()); err != nil {
			return err
		}
		_, err = tx.Exec(`DELETE FROM orgs WHERE id = ?`, id)
		return err
	})
	return moved, err
}

// choresOf returns the chores of organization orgID, 0 when it has none.
func choresOf(tx *sql.Tx, orgID int64) (int64, error) {
	var id int64
	err := tx.QueryRow(`SELECT id FROM projects WHERE org_id = ? AND kind = 'chores'`, orgID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// mergeChores moves what the chores of organization from hold into those
// of organization to, and deletes them. Their modules join the module of
// the same name there, else move along, after the others; their items
// follow, the top-level ones after those there, keeping their sub-items
// and prerequisites, all within one project still, but not their places
// on the flow chart, which the other lays out anew; so does the trash.
// Their description, if any, goes after the other's.
func mergeChores(tx *sql.Tx, from, to, now int64) error {
	src, err := choresOf(tx, from)
	if err != nil || src == 0 {
		return err
	}
	dst, err := choresOf(tx, to)
	if err != nil {
		return err
	}
	if dst == 0 {
		return fmt.Errorf("找不到组织 %d 的杂务", to)
	}
	var description string
	if err := tx.QueryRow(`SELECT description FROM projects WHERE id = ?`, src).Scan(&description); err != nil {
		return err
	}
	type module struct {
		id   int64
		name string
	}
	rows, err := tx.Query(`SELECT id, name FROM modules WHERE project_id = ? ORDER BY sort_order, id`, src)
	if err != nil {
		return err
	}
	var modules []module
	for rows.Next() {
		var m module
		if err := rows.Scan(&m.id, &m.name); err != nil {
			rows.Close()
			return err
		}
		modules = append(modules, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, m := range modules {
		var same int64
		err := tx.QueryRow(`SELECT id FROM modules WHERE project_id = ? AND name = ?`, dst, m.name).Scan(&same)
		if errors.Is(err, sql.ErrNoRows) {
			if _, err := tx.Exec(`UPDATE modules SET project_id = ?1,
				sort_order = (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM modules WHERE project_id = ?1) WHERE id = ?2`, dst, m.id); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		for _, q := range []string{
			`UPDATE items SET module_id = ?1 WHERE module_id = ?2`,
			`UPDATE trash SET module_id = ?1 WHERE module_id = ?2`,
		} {
			if _, err := tx.Exec(q, same, m.id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM modules WHERE id = ?`, m.id); err != nil {
			return err
		}
	}
	for _, q := range []struct {
		query string
		args  []any
	}{
		{`UPDATE items SET sort_order = sort_order + (SELECT COALESCE(MAX(sort_order), 0) FROM items WHERE project_id = ?)
			WHERE project_id = ? AND parent_id IS NULL`, []any{dst, src}},
		{`DELETE FROM item_canvas WHERE item_id IN (SELECT id FROM items WHERE project_id = ?)`, []any{src}},
		{`UPDATE items SET project_id = ?, updated_at = ? WHERE project_id = ?`, []any{dst, now, src}},
		{`UPDATE trash SET project_id = ?, canvas_x = NULL, canvas_y = NULL WHERE project_id = ?`, []any{dst, src}},
		{`UPDATE projects SET description = description || CASE WHEN description = '' THEN '' ELSE char(10) || char(10) END || ?1,
			updated_at = ?2 WHERE id = ?3 AND ?1 != ''`, []any{description, now, dst}},
		{`DELETE FROM projects WHERE id = ?`, []any{src}},
	} {
		if _, err := tx.Exec(q.query, q.args...); err != nil {
			return err
		}
	}
	return nil
}

// SetProjectOrg moves the project with id to the organization orgID, at the
// end of its projects. The names of projects are unique among all
// organizations, but it may not take the name of the chores there. The
// chores stay in their organization.
func (s *Store) SetProjectOrg(id, orgID int64) (Project, error) {
	var p Project
	err := s.inTx(func(tx *sql.Tx) error {
		if _, err := orgIn(tx, orgID); err != nil {
			return err
		}
		cur, err := projectIn(tx, id)
		if err != nil {
			return err
		}
		if cur.Kind == KindChores {
			return userErr("杂务不能移到别的组织")
		}
		if cur.OrgID == orgID {
			p = cur
			return nil
		}
		if err := projectNameFree(tx, cur.Name, id, orgID, KindProject); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE projects SET org_id = ?, updated_at = ?,
			sort_order = (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM projects) WHERE id = ?`, orgID, s.millis(), id); err != nil {
			return err
		}
		p, err = projectIn(tx, id)
		return err
	})
	return p, err
}
