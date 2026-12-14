package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

// AIChangeEntry is a change an AI app made, as 改动记录 lists it.
type AIChangeEntry struct {
	ID     int64  `json:"id"`
	At     int64  `json:"at"`
	Client string `json:"client"`
	// Session groups the changes of one connection; "" when unknown.
	Session string `json:"session"`
	// AgentSession is the AI app's conversation, as a link of
	// internal/sessions; "" when the app did not tell it.
	AgentSession string `json:"agentSession"`
	Action       string `json:"action"`
	Target       string `json:"target"`
	TargetID     int64  `json:"targetId"`
	ProjectID    int64  `json:"projectId"`
	// ProjectName is the project's name now, "" when it is gone.
	ProjectName string `json:"projectName"`
	OrgID       int64  `json:"orgId"`
	// Title is the item's title (for a prerequisite, the later item's) or
	// the module's name now; as recorded when it is gone.
	Title string `json:"title"`
	// Gone is set when what it changed is no longer there: deleted, or in
	// the trash.
	Gone bool `json:"gone"`
	// UndoneAt is when it was undone, or 0.
	UndoneAt int64 `json:"undoneAt"`
	// CanUndoTogether means this change and another in the same session
	// are still pending, even if the other is outside the current filter.
	CanUndoTogether bool `json:"canUndoTogether"`
	// Text says what it did, such as 把「切枪卡顿」标为完成; the caller writes it.
	Text string `json:"text"`
	// Before and After are the fields changed, as recorded.
	Before map[string]any `json:"-"`
	After  map[string]any `json:"-"`
}

// AIChangeFilter picks the changes AIChanges lists; zero values pick all.
type AIChangeFilter struct {
	ProjectID int64  `json:"projectId"`
	Session   string `json:"session"`
	// AgentSession picks the changes of one conversation of an AI app.
	AgentSession string `json:"agentSession"`
	// Target and TargetID pick the changes of one item or project.
	Target   string `json:"target"`
	TargetID int64  `json:"targetId"`
	// Limit is how many at most, the last first; 0 for 500.
	Limit int `json:"limit"`
}

// AIChanges lists the changes AI apps made, the last first.
func (s *Store) AIChanges(f AIChangeFilter) ([]AIChangeEntry, error) {
	if f.Limit <= 0 {
		f.Limit = 500
	}
	rows, err := s.conn().Query(`SELECT c.id, c.at, c.client, c.session, c.agent_session, c.action, c.target, c.target_id, c.project_id,
			c.before, c.after, COALESCE(c.undone_at, 0), COALESCE(p.name, ''), COALESCE(p.org_id, 0),
			CASE c.target
				WHEN 'module' THEN (SELECT name FROM modules WHERE id = c.target_id)
				WHEN 'project' THEN p.name
				ELSE (SELECT title FROM items WHERE id = c.target_id) END,
			CASE WHEN c.session <> '' AND c.undone_at IS NULL THEN EXISTS (
				SELECT 1 FROM ai_changes peer
				WHERE peer.session = c.session AND peer.id <> c.id AND peer.undone_at IS NULL
			) ELSE 0 END
		FROM ai_changes c LEFT JOIN projects p ON p.id = c.project_id
		WHERE (?1 = 0 OR c.project_id = ?1) AND (?2 = '' OR c.session = ?2)
			AND (?3 = '' OR (c.target = ?3 AND c.target_id = ?4)) AND (?6 = '' OR c.agent_session = ?6)
		ORDER BY c.id DESC LIMIT ?5`, f.ProjectID, f.Session, f.Target, f.TargetID, f.Limit, f.AgentSession)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIChangeEntry{}
	for rows.Next() {
		var (
			e             AIChangeEntry
			before, after string
			title         sql.NullString
		)
		if err := rows.Scan(&e.ID, &e.At, &e.Client, &e.Session, &e.AgentSession, &e.Action, &e.Target, &e.TargetID, &e.ProjectID,
			&before, &after, &e.UndoneAt, &e.ProjectName, &e.OrgID, &title, &e.CanUndoTogether); err != nil {
			return nil, err
		}
		e.Before, e.After = fields(before), fields(after)
		e.Title, e.Gone = title.String, !title.Valid
		if e.Gone {
			e.Title = recordedTitle(e.After, e.Before)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func fields(v string) map[string]any {
	m := map[string]any{}
	if v != "" {
		_ = json.Unmarshal([]byte(v), &m)
	}
	return m
}

// recordedTitle is the title or name a change recorded.
func recordedTitle(maps ...map[string]any) string {
	for _, m := range maps {
		for _, k := range []string{"title", "name"} {
			if s := Text(m, k); s != "" {
				return s
			}
		}
	}
	return ""
}

// Num reads a number recorded in fields, 0 when missing.
func Num(m map[string]any, key string) int64 {
	switch v := m[key].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}

// Text reads a text recorded in fields, "" when missing.
func Text(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// SessionChanges returns the changes made in session not undone yet, by
// id, for UndoAIChanges.
func (s *Store) SessionChanges(session string) ([]int64, error) {
	if session == "" {
		return nil, userErr("没有会话")
	}
	rows, err := s.conn().Query(`SELECT id FROM ai_changes WHERE session = ? AND undone_at IS NULL ORDER BY id`, session)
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

// UndoIssue is why a change was not undone.
type UndoIssue struct {
	ChangeID int64  `json:"changeId"`
	Reason   string `json:"reason"`
}

// UndoResult is what UndoAIChanges did.
type UndoResult struct {
	Undone []int64 `json:"undone"`
	// Conflicts are the changes whose target changed again after them.
	// Without force none of the changes is undone when there are any.
	Conflicts []UndoIssue `json:"conflicts"`
	// Skipped are the changes that cannot be undone, such as those whose
	// item is gone; the others are undone all the same.
	Skipped []UndoIssue `json:"skipped"`
	// Projects are those the undoing changed.
	Projects []int64 `json:"-"`
}

var errUndoConflicts = errors.New("undo conflicts")

// UndoAIChanges undoes the changes ids, the last made first, in one
// transaction. Each puts back the fields it changed, as they were before
// it; a change of something changed again since is a conflict: without
// force, nothing is undone and the conflicts are returned for the user to
// decide; with force, its fields are put back all the same. Items an AI
// app made go to the trash; items it moved to the trash come back.
func (s *Store) UndoAIChanges(ids []int64, force bool) (UndoResult, error) {
	res := UndoResult{Undone: []int64{}, Conflicts: []UndoIssue{}, Skipped: []UndoIssue{}}
	if len(ids) == 0 {
		return res, userErr("没有要撤回的改动")
	}
	order := slices.Clone(ids)
	slices.Sort(order)
	order = slices.Compact(order)
	slices.Reverse(order)
	projects := map[int64]bool{}
	err := s.inTx(func(tx *sql.Tx) error {
		u := &undoer{s: s, tx: tx, now: s.millis()}
		for _, id := range order {
			c, err := aiChangeIn(tx, id)
			if errors.Is(err, ErrNotFound) {
				res.Skipped = append(res.Skipped, UndoIssue{id, "这条记录已经过期清理了"})
				continue
			}
			if err != nil {
				return err
			}
			if c.undoneAt != 0 {
				res.Skipped = append(res.Skipped, UndoIssue{id, "已经撤回过了"})
				continue
			}
			conflict, err := u.check(c)
			if isUserErr(err) {
				res.Skipped = append(res.Skipped, UndoIssue{id, err.Error()})
				continue
			}
			if err != nil {
				return err
			}
			if conflict != "" {
				res.Conflicts = append(res.Conflicts, UndoIssue{id, conflict})
				if !force {
					continue
				}
			}
			// One change undone whole or not at all.
			if _, err := tx.Exec(`SAVEPOINT undo_change`); err != nil {
				return err
			}
			u.touched = nil
			if err := u.apply(c, conflict == ""); err != nil {
				if _, e := tx.Exec(`ROLLBACK TO undo_change`); e != nil {
					return e
				}
				if _, e := tx.Exec(`RELEASE undo_change`); e != nil {
					return e
				}
				if isUserErr(err) {
					res.Skipped = append(res.Skipped, UndoIssue{id, err.Error()})
					continue
				}
				return err
			}
			if _, err := tx.Exec(`RELEASE undo_change`); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE ai_changes SET undone_at = ? WHERE id = ?`, u.now, id); err != nil {
				return err
			}
			res.Undone = append(res.Undone, id)
			projects[c.projectID] = true
			for _, p := range u.touched {
				projects[p] = true
			}
		}
		if len(res.Conflicts) > 0 && !force {
			return errUndoConflicts
		}
		return nil
	})
	if errors.Is(err, errUndoConflicts) {
		res.Undone = []int64{}
		return res, nil
	}
	if err != nil {
		return UndoResult{}, err
	}
	for p := range projects {
		res.Projects = append(res.Projects, p)
	}
	slices.Sort(res.Projects)
	return res, nil
}

func isUserErr(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

// aiChange is a row of ai_changes, to undo.
type aiChange struct {
	id, at, targetID, projectID, prevAt, undoneAt int64
	action, target                                string
	before, after                                 map[string]any
}

func aiChangeIn(tx *sql.Tx, id int64) (aiChange, error) {
	var (
		c             aiChange
		before, after string
	)
	err := tx.QueryRow(`SELECT id, at, target_id, project_id, prev_at, COALESCE(undone_at, 0), action, target, before, after
		FROM ai_changes WHERE id = ?`, id).
		Scan(&c.id, &c.at, &c.targetID, &c.projectID, &c.prevAt, &c.undoneAt, &c.action, &c.target, &before, &after)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	c.before, c.after = fields(before), fields(after)
	return c, err
}

// undoer undoes changes in a transaction.
type undoer struct {
	s     *Store
	tx    *sql.Tx
	now   int64
	batch int64 // the trash batch of the items it trashes, 0 until one
	// touched are the projects besides the change's own that the last
	// change undone changed.
	touched []int64
}

var errItemGone = userErr("改进点已经不在了（删除或在回收站里）")

// item returns the item a change changed, or errItemGone.
func (u *undoer) item(id int64) (Item, error) {
	it, err := itemIn(u.tx, id)
	if errors.Is(err, ErrNotFound) {
		return it, errItemGone
	}
	return it, err
}

// check tells why a change can no longer be undone as it is (a conflict
// the user may force), or returns an *Error when it cannot be at all.
func (u *undoer) check(c aiChange) (string, error) {
	switch c.action {
	case "create_items", "update_item", "set_item_status":
		it, err := u.item(c.targetID)
		if err != nil {
			return "", err
		}
		if it.UpdatedAt != c.at {
			return "「" + clipTitle(it.Title) + "」在这之后又被改过", nil
		}
	case "update_project":
		p, err := projectIn(u.tx, c.targetID)
		if errors.Is(err, ErrNotFound) {
			return "", userErr("项目已经删除了")
		}
		if err != nil {
			return "", err
		}
		if p.UpdatedAt != c.at {
			return "项目「" + p.Name + "」在这之后又被改过", nil
		}
	case "move_items":
		it, err := u.item(c.targetID)
		if err != nil {
			return "", err
		}
		if it.ProjectID != Num(c.after, "projectId") || it.ParentID != Num(c.after, "parentId") {
			return "「" + clipTitle(it.Title) + "」在这之后又被移动过", nil
		}
	case "trash_items":
		if _, err := u.trashEntry(c); err != nil {
			return "", err
		}
	case "create_module":
		if _, err := moduleIn(u.tx, c.targetID); errors.Is(err, ErrNotFound) {
			return "", userErr("模块已经删除了")
		} else if err != nil {
			return "", err
		}
		var n int
		if err := u.tx.QueryRow(`SELECT COUNT(*) FROM items WHERE module_id = ?`, c.targetID).Scan(&n); err != nil {
			return "", err
		}
		if n > 0 {
			return "", userErr("模块里已经有改进点，不能删除")
		}
	case "link_items":
		var n int
		if err := u.tx.QueryRow(`SELECT COUNT(*) FROM item_deps WHERE from_id = ? AND to_id = ?`,
			Num(c.after, "before"), Num(c.after, "after")).Scan(&n); err != nil {
			return "", err
		}
		if Text(c.after, "change") == "remove" && n > 0 {
			return "", userErr("这条前置关系已经加回来了")
		}
		if Text(c.after, "change") != "remove" && n == 0 {
			return "", userErr("这条前置关系已经去掉了")
		}
	default:
		return "", userErr("这种改动不能撤回")
	}
	return "", nil
}

func (u *undoer) trashEntry(c aiChange) (int64, error) {
	var id int64
	err := u.tx.QueryRow(`SELECT id FROM trash WHERE batch = ? AND item_id = ?`, Num(c.after, "batch"), c.targetID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, userErr("回收站里已经没有它了（已经恢复或彻底删除）")
	}
	return id, err
}

// apply undoes a change. clean tells it was the target's last change: the
// target then gets back the time it changed before it.
func (u *undoer) apply(c aiChange, clean bool) error {
	tx, now := u.tx, u.now
	switch c.action {
	case "create_items":
		if u.batch == 0 {
			if err := tx.QueryRow(`SELECT COALESCE(MAX(batch), 0) + 1 FROM trash`).Scan(&u.batch); err != nil {
				return err
			}
		}
		return trashItemIn(tx, c.targetID, u.batch, now)
	case "update_item":
		if err := u.restoreItemFields(c); err != nil {
			return err
		}
	case "set_item_status":
		if err := u.restoreStatus(c); err != nil {
			return err
		}
	case "update_project":
		if err := u.restoreProject(c); err != nil {
			return err
		}
		if clean && c.prevAt > 0 {
			_, err := tx.Exec(`UPDATE projects SET updated_at = ? WHERE id = ?`, c.prevAt, c.targetID)
			return err
		}
		return nil
	case "move_items":
		if err := u.restorePlace(c); err != nil {
			return err
		}
	case "trash_items":
		entry, err := u.trashEntry(c)
		if err != nil {
			return err
		}
		_, err = restoreIn(tx, []int64{entry}, now)
		return err
	case "create_module":
		_, err := tx.Exec(`DELETE FROM modules WHERE id = ?`, c.targetID)
		return err
	case "link_items":
		from, to := Num(c.after, "before"), Num(c.after, "after")
		if Text(c.after, "change") == "remove" {
			_, err := addDepIn(tx, from, to, now)
			return err
		}
		_, err := tx.Exec(`DELETE FROM item_deps WHERE from_id = ? AND to_id = ?`, from, to)
		return err
	default:
		return userErr("这种改动不能撤回")
	}
	if clean && c.prevAt > 0 {
		_, err := tx.Exec(`UPDATE items SET updated_at = ? WHERE id = ?`, c.prevAt, c.targetID)
		return err
	}
	return nil
}

// restoreItemFields puts back what update_item changed.
func (u *undoer) restoreItemFields(c aiChange) error {
	it, err := u.item(c.targetID)
	if err != nil {
		return err
	}
	tx, now := u.tx, u.now
	for key := range c.before {
		var err error
		switch key {
		case "note":
			_, err = tx.Exec(`UPDATE items SET note = ?, updated_at = ? WHERE id = ?`, Text(c.before, key), now, it.ID)
		case "title":
			if _, err = tx.Exec(`UPDATE items SET title = ?, updated_at = ? WHERE id = ?`, Text(c.before, key), now, it.ID); err == nil {
				err = syncAutoTitles(tx, it.ParentID)
			}
		case "type":
			_, err = tx.Exec(`UPDATE items SET type = ?, updated_at = ? WHERE id = ?`, Text(c.before, key), now, it.ID)
		case "moduleId":
			m := Num(c.before, key)
			if m != 0 && checkModule(tx, it.ProjectID, m) != nil {
				m = 0 // the module is gone: 未分类
			}
			_, err = tx.Exec(`UPDATE items SET module_id = ?, updated_at = ? WHERE id = ?`, nullable(m), now, it.ID)
		case "deeplink":
			_, err = tx.Exec(`UPDATE items SET deeplink = ?, updated_at = ? WHERE id = ?`, Text(c.before, key), now, it.ID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// restoreStatus puts back the status set_item_status changed, with its
// times. The items its completion carried go back; the items it carried
// when done before are carried again.
func (u *undoer) restoreStatus(c aiChange) error {
	it, err := u.item(c.targetID)
	if err != nil {
		return err
	}
	tx, now := u.tx, u.now
	if it.Status == StatusDone {
		if err := uncarryDone(tx, it.ID, now); err != nil {
			return err
		}
	}
	status := ItemStatus(Text(c.before, "status"))
	if !status.valid() {
		return userErr("记录里没有原来的状态")
	}
	if _, err := tx.Exec(`UPDATE items SET status = ?, started_at = ?, done_at = ?, done_with = ?, scheduled_at = ?,
			reminded_at = NULL, updated_at = ? WHERE id = ?`,
		status, nullable(Num(c.before, "startedAt")), nullable(Num(c.before, "doneAt")), nullable(Num(c.before, "doneWith")),
		nullable(Num(c.before, "scheduledAt")), now, it.ID); err != nil {
		return err
	}
	// A recurring item keeps its rule as it was, and forgets the round
	// the change finished.
	if _, ok := c.before["repeat"]; ok {
		if _, err := tx.Exec(`UPDATE items SET repeat_rule = ? WHERE id = ?`, nullableText(Text(c.before, "repeat")), it.ID); err != nil {
			return err
		}
	}
	if c.after["round"] == true {
		if _, err := tx.Exec(`DELETE FROM item_rounds WHERE item_id = ? AND done_at = ?`, it.ID, c.at); err != nil {
			return err
		}
	}
	if status == StatusDone {
		return carryDone(tx, it.ID, now)
	}
	return nil
}

// restoreProject puts back what update_project changed.
func (u *undoer) restoreProject(c aiChange) error {
	p, err := projectIn(u.tx, c.targetID)
	if err != nil {
		return err
	}
	tx, now := u.tx, u.now
	if _, ok := c.before["description"]; ok {
		if _, err := tx.Exec(`UPDATE projects SET description = ?, updated_at = ? WHERE id = ?`, Text(c.before, "description"), now, p.ID); err != nil {
			return err
		}
	}
	if name := Text(c.before, "name"); name != "" {
		if err := projectNameFree(tx, name, p.ID, p.OrgID, p.Kind); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE projects SET name = ?, updated_at = ? WHERE id = ?`, name, now, p.ID); err != nil {
			return err
		}
	}
	if stage := ProjectStage(Text(c.before, "stage")); stage != "" {
		if !stage.valid() {
			return userErr("记录里的阶段不对")
		}
		if _, err := tx.Exec(`UPDATE projects SET stage = ?, stage_at = ?, updated_at = ? WHERE id = ?`,
			stage, Num(c.before, "stageAt"), now, p.ID); err != nil {
			return err
		}
		// The stage it came to is no longer one of its history.
		if _, err := tx.Exec(`DELETE FROM project_stages WHERE project_id = ? AND stage = ? AND at = ?`,
			p.ID, Text(c.after, "stage"), Num(c.after, "stageAt")); err != nil {
			return err
		}
	}
	return nil
}

// restorePlace puts an item move_items moved back where it was: its
// project, its module, under its parent between the items it was between.
func (u *undoer) restorePlace(c aiChange) error {
	it, err := u.item(c.targetID)
	if err != nil {
		return err
	}
	tx := u.tx
	if project := Num(c.before, "projectId"); project != 0 && project != it.ProjectID {
		if err := u.s.moveToProject(project)(tx, it); err != nil {
			return err
		}
		u.touched = append(u.touched, it.ProjectID)
		if it, err = itemIn(tx, it.ID); err != nil {
			return err
		}
	}
	if m := Num(c.before, "moduleId"); m != it.ModuleID {
		if m != 0 && checkModule(tx, it.ProjectID, m) != nil {
			m = 0
		}
		if _, err := tx.Exec(`UPDATE items SET module_id = ?, updated_at = ? WHERE id = ?`, nullable(m), u.now, it.ID); err != nil {
			return err
		}
	}
	return u.place(it, Num(c.before, "parentId"), Num(c.before, "prev"), Num(c.before, "next"))
}

// place puts the item under parent, or at the top level for 0, right
// after prev or else right before next when they are there, else last.
// A parent gone, in another project or under the item puts it at the
// top level.
func (u *undoer) place(it Item, parent, prev, next int64) error {
	tx := u.tx
	if parent != 0 {
		p, err := itemIn(tx, parent)
		if err != nil || p.ProjectID != it.ProjectID {
			parent = 0
		} else if under, err := within(tx, parent, it.ID); err != nil {
			return err
		} else if under {
			parent = 0
		}
	}
	ids, err := childIDs(tx, it.ProjectID, parent)
	if err != nil {
		return err
	}
	ids = slices.DeleteFunc(ids, func(v int64) bool { return v == it.ID })
	at := len(ids)
	if i := slices.Index(ids, prev); prev != 0 && i >= 0 {
		at = i + 1
	} else if i := slices.Index(ids, next); next != 0 && i >= 0 {
		at = i
	}
	ids = slices.Insert(ids, at, it.ID)
	if parent != it.ParentID {
		if _, err := tx.Exec(`UPDATE items SET parent_id = ?, updated_at = ? WHERE id = ?`, nullable(parent), u.now, it.ID); err != nil {
			return err
		}
	}
	if err := renumber(tx, `UPDATE items SET sort_order = ? WHERE id = ?`, ids); err != nil {
		return err
	}
	return syncAutoTitles(tx, it.ParentID, parent)
}
