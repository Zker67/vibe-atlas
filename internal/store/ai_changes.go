package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// AIChange is a change an AI app made through MCP, as an item or project
// shows it: who made it, with which tool, and when.
type AIChange struct {
	// Client is the name the AI app gave itself, such as claude-code.
	Client string `json:"client"`
	// Action is the MCP tool it used, such as set_item_status.
	Action string `json:"action"`
	// At is when, in Unix milliseconds.
	At int64 `json:"at"`
}

// AIChangeDraft is a change an AI app made, to record.
type AIChangeDraft struct {
	// At is the updated_at the change left on its target, for the target
	// to show it as its last change; for a change that does not touch
	// updated_at (moving, prerequisites), the time it was made.
	At     int64
	Client string
	// Session is the connection the app made it in, which groups its
	// changes in 改动记录: the bridge process, or the MCP session of an app
	// connected over HTTP; "" when unknown.
	Session string
	// AgentSession is the app's own conversation, as a link of
	// internal/sessions, when the app told it; else "".
	AgentSession string
	// PrevAt is the target's updated_at before the change, which undoing it
	// puts back; 0 for a target it made or one without updated_at.
	PrevAt int64
	Action string
	// Target is item, project, module or dep.
	Target    string
	TargetID  int64
	ProjectID int64
	// Before and After are the fields changed, as they were and became;
	// marshalled to JSON. nil for none.
	Before any
	After  any
}

// The subqueries that give an item and a project the AI change that is
// their last one: the latest change recorded at their updated_at.
const (
	itemAIChange = `(SELECT json_object('client', c.client, 'action', c.action, 'at', c.at) FROM ai_changes c
		WHERE c.target = 'item' AND c.target_id = items.id AND c.at = items.updated_at AND c.undone_at IS NULL ORDER BY c.id DESC LIMIT 1)`
	projectAIChange = `(SELECT json_object('client', c.client, 'action', c.action, 'at', c.at) FROM ai_changes c
		WHERE c.target = 'project' AND c.target_id = p.id AND c.at = p.updated_at AND c.undone_at IS NULL ORDER BY c.id DESC LIMIT 1)`
)

func decodeAIChange(v sql.NullString) *AIChange {
	if !v.Valid || v.String == "" {
		return nil
	}
	var c AIChange
	if json.Unmarshal([]byte(v.String), &c) != nil {
		return nil
	}
	return &c
}

// RecordAIChange keeps a change an AI app made.
func (s *Store) RecordAIChange(d AIChangeDraft) error {
	switch d.Target {
	case "item", "project", "module", "dep":
	default:
		return userErr("未知的改动对象：%s", d.Target)
	}
	if d.At == 0 {
		d.At = s.millis()
	}
	before, err := marshalFields(d.Before)
	if err != nil {
		return err
	}
	after, err := marshalFields(d.After)
	if err != nil {
		return err
	}
	_, err = s.conn().Exec(`INSERT INTO ai_changes (at, source, client, session, agent_session, prev_at, action, target, target_id, project_id, before, after)
		VALUES (?, 'mcp', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, d.At, d.Client, d.Session, d.AgentSession, d.PrevAt, d.Action, d.Target, d.TargetID, d.ProjectID, before, after)
	return err
}

func marshalFields(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	b, err := json.Marshal(v)
	return string(b), err
}

// AIChangeCount is how many changes AI apps made since since, in Unix
// milliseconds.
func (s *Store) AIChangeCount(since int64) (int, error) {
	var n int
	err := s.conn().QueryRow(`SELECT COUNT(*) FROM ai_changes WHERE at >= ?`, since).Scan(&n)
	return n, err
}

// PurgeAIChangesBefore deletes the changes made before t, in Unix
// milliseconds, and returns how many.
func (s *Store) PurgeAIChangesBefore(t int64) (int, error) {
	res, err := s.conn().Exec(`DELETE FROM ai_changes WHERE at < ?`, t)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// ConflictError is returned when a text was to replace one that changed
// since the caller read it: Current is the text now, UpdatedAt when it
// changed.
type ConflictError struct {
	Current   string
	UpdatedAt int64
}

func (e *ConflictError) Error() string {
	return "内容在你读取之后被改过了，请基于最新内容重新修改"
}

// IsConflict tells whether err is a *ConflictError, and returns it.
func IsConflict(err error) (*ConflictError, bool) {
	var c *ConflictError
	ok := errors.As(err, &c)
	return c, ok
}

// joinText puts add after text, apart by a blank line.
func joinText(text, add string) string {
	text = strings.TrimRight(text, "\r\n\t ")
	if text == "" {
		return add
	}
	return text + "\n\n" + add
}

// WriteItemNote adds text after the item's notes, apart by a blank line,
// or with replace, puts text in their place. With expected other than 0,
// it fails with a *ConflictError unless the item's updated_at is expected.
// The check and the write are one transaction.
func (s *Store) WriteItemNote(id int64, text string, replace bool, expected int64) (Item, error) {
	return s.updateItem(id, func(tx *sql.Tx, it Item) error {
		if expected != 0 && it.UpdatedAt != expected {
			return &ConflictError{Current: it.Note, UpdatedAt: it.UpdatedAt}
		}
		note := text
		if !replace {
			note = joinText(it.Note, text)
		}
		if err := checkText(note, "备注"); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE items SET note = ?, updated_at = ? WHERE id = ?`, note, s.millis(), id)
		return err
	})
}

// WriteProjectDescription is WriteItemNote for a project's description.
func (s *Store) WriteProjectDescription(id int64, text string, replace bool, expected int64) (Project, error) {
	var p Project
	err := s.inTx(func(tx *sql.Tx) error {
		current, err := projectIn(tx, id)
		if err != nil {
			return err
		}
		if expected != 0 && current.UpdatedAt != expected {
			return &ConflictError{Current: current.Description, UpdatedAt: current.UpdatedAt}
		}
		description := text
		if !replace {
			description = joinText(current.Description, text)
		}
		if err := checkText(description, "项目说明"); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE projects SET description = ?, updated_at = ? WHERE id = ?`, description, s.millis(), id); err != nil {
			return err
		}
		p, err = projectIn(tx, id)
		return err
	})
	return p, err
}

// BatchItem is one of the items CreateItems adds.
type BatchItem struct {
	NewItem
	// Module is the name of the item's module, used when ModuleID is 0;
	// "" for none. A module of that name is made when CreateModule is
	// set, else it must exist.
	Module       string
	CreateModule bool
	// Parent is the place in the batch, counted from 1, of the item this
	// one goes under, which comes before it; 0 for none. It wins over
	// ParentID.
	Parent int
}

// CreateItems adds the items to the project, in their order, all at once:
// when one fails, none is added, and no module is made.
func (s *Store) CreateItems(projectID int64, batch []BatchItem) ([]Item, error) {
	if len(batch) == 0 {
		return nil, userErr("没有要新建的改进点")
	}
	checked := make([]NewItem, len(batch))
	for i, b := range batch {
		b.ProjectID = projectID
		in, err := checkNewItem(b.NewItem)
		if err != nil {
			return nil, userErr("第 %d 条：%s", i+1, err.Error())
		}
		if b.Parent < 0 || b.Parent > i {
			return nil, userErr("第 %d 条：上级必须是它前面的一条", i+1)
		}
		checked[i] = in
	}
	var out []Item
	err := s.inTx(func(tx *sql.Tx) error {
		if _, err := projectIn(tx, projectID); err != nil {
			return err
		}
		ids := make([]int64, len(batch))
		for i, b := range batch {
			in := checked[i]
			if b.Parent > 0 {
				in.ParentID = ids[b.Parent-1]
			}
			if in.ModuleID == 0 && strings.TrimSpace(b.Module) != "" {
				m, err := s.moduleNamed(tx, projectID, b.Module, b.CreateModule)
				if err != nil {
					return userErr("第 %d 条：%s", i+1, err.Error())
				}
				in.ModuleID = m
			}
			id, err := s.insertItem(tx, in)
			if err != nil {
				return userErr("第 %d 条：%s", i+1, err.Error())
			}
			ids[i] = id
		}
		out = make([]Item, 0, len(ids))
		for _, id := range ids {
			it, err := itemIn(tx, id)
			if err != nil {
				return err
			}
			out = append(out, it)
		}
		return nil
	})
	return out, err
}

// moduleNamed returns the id of the project's module named name, ignoring
// the case of Latin letters; when there is none, it makes one with create,
// else fails.
func (s *Store) moduleNamed(tx *sql.Tx, projectID int64, name string, create bool) (int64, error) {
	name, err := cleanLine(name, "模块名称", maxModuleName)
	if err != nil {
		return 0, err
	}
	var id int64
	err = tx.QueryRow(`SELECT id FROM modules WHERE project_id = ? AND name = ?`, projectID, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if !create {
		return 0, userErr("这个项目里没有「%s」模块", name)
	}
	res, err := tx.Exec(`INSERT INTO modules (project_id, name, sort_order, created_at)
		VALUES (?, ?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM modules WHERE project_id = ?), ?)`,
		projectID, name, projectID, s.millis())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
