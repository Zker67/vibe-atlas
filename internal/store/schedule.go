package store

import (
	"database/sql"
	"errors"
	"time"
)

// DueItem is a scheduled item whose time has come, together with the
// project and organization it belongs to, for desktop notifications and
// cross-project badges.
type DueItem struct {
	Item        Item   `json:"item"`
	ProjectName string `json:"projectName"`
	OrgID       int64  `json:"orgId"`
	OrgName     string `json:"orgName"`
}

// ScheduleItem sets an item's status to scheduled with target time at
// (Unix milliseconds) and clears any prior reminder mark so the app
// reminds the user again when at arrives. A recurring item stays one: at
// is the time of its round.
func (s *Store) ScheduleItem(id, at int64) (Item, error) {
	if at <= 0 {
		return Item{}, userErr("请先设置有效的定时时间")
	}
	return s.updateItem(id, s.scheduleTx(at, nil))
}

// ScheduleItems schedules each item in ids for at, in one transaction, as
// ScheduleItem does.
func (s *Store) ScheduleItems(ids []int64, at int64) ([]Item, error) {
	if at <= 0 {
		return nil, userErr("请先设置有效的定时时间")
	}
	return s.updateItems(ids, s.scheduleTx(at, nil))
}

// ScheduleItemRepeat schedules an item for at with the repeat rule given
// (see ParseRepeat; the parts left out are taken from at), or, with ""
// or RepeatOff, for at once, no longer recurring. Recurring, the item is
// due at the first time of the rule at or after at, and not before now.
func (s *Store) ScheduleItemRepeat(id, at int64, repeat string) (Item, error) {
	if at <= 0 {
		return Item{}, userErr("请先设置有效的定时时间")
	}
	return s.updateItem(id, s.scheduleTx(at, &repeat))
}

// ScheduleItemsRepeat schedules each item in ids as ScheduleItemRepeat
// does, in one transaction.
func (s *Store) ScheduleItemsRepeat(ids []int64, at int64, repeat string) ([]Item, error) {
	if at <= 0 {
		return nil, userErr("请先设置有效的定时时间")
	}
	return s.updateItems(ids, s.scheduleTx(at, &repeat))
}

// SnoozeItem moves a scheduled (or any) item's reminder time to at and
// clears its reminded_at mark so it fires again at the new time. A
// recurring item puts off this round only.
func (s *Store) SnoozeItem(id, at int64) (Item, error) {
	return s.ScheduleItem(id, at)
}

// UnscheduleItem clears a scheduled item's timer, and its repeat, and
// returns it to todo. Items in other statuses keep their status.
func (s *Store) UnscheduleItem(id int64) (Item, error) {
	return s.updateItem(id, func(tx *sql.Tx, it Item) error {
		if it.Status != StatusScheduled && it.ScheduledAt == 0 && it.RemindedAt == 0 && it.Repeat == "" {
			return nil
		}
		now := s.millis()
		if it.Status == StatusScheduled {
			_, err := tx.Exec(`UPDATE items SET status = 'todo', scheduled_at = NULL, reminded_at = NULL, repeat_rule = NULL, updated_at = ? WHERE id = ?`, now, id)
			return err
		}
		_, err := tx.Exec(`UPDATE items SET scheduled_at = NULL, reminded_at = NULL, repeat_rule = NULL, updated_at = ? WHERE id = ?`, now, id)
		return err
	})
}

// scheduleTx schedules an item for at. repeat nil keeps its repeat as it
// is; "" or RepeatOff clears it; else it is the rule to set.
func (s *Store) scheduleTx(at int64, repeat *string) func(tx *sql.Tx, it Item) error {
	return func(tx *sql.Tx, it Item) error {
		now := s.millis()
		rule := it.Repeat
		if it.Status == StatusDone {
			rule = "" // a repeat that ended does not come back by itself
		}
		if repeat != nil {
			rule = ""
			if *repeat != "" && *repeat != RepeatOff {
				r, err := ParseRepeat(*repeat, time.UnixMilli(at))
				if err != nil {
					return err
				}
				first := r.First(time.UnixMilli(at), time.UnixMilli(now))
				if first.IsZero() {
					return userErr("按这个结束条件，不会再提醒了")
				}
				rule = r.String()
				at = first.UnixMilli()
			}
		}
		if _, err := tx.Exec(`UPDATE items SET status = 'scheduled', scheduled_at = ?, reminded_at = NULL, done_at = NULL, done_with = NULL,
				repeat_rule = ?, updated_at = ? WHERE id = ?`,
			at, nullableText(rule), now, it.ID); err != nil {
			return err
		}
		if it.Status == StatusDone {
			return uncarryDone(tx, it.ID, now)
		}
		return nil
	}
}

// Round is one round of a recurring item, done.
type Round struct {
	// DueAt is when the round was due, 0 when it was not known.
	DueAt int64 `json:"dueAt"`
	// StartedAt is when the round was started, 0 when it was done without.
	StartedAt int64 `json:"startedAt"`
	DoneAt    int64 `json:"doneAt"`
}

// Rounds are the rounds a recurring item has done.
type Rounds struct {
	// Total is how many there are.
	Total int `json:"total"`
	// ThisRule is how many of them the rule it has now counts: those due
	// since that rule started, as its COUNT takes them.
	ThisRule int `json:"thisRule"`
	// Recent are the last ones, the last done first, at most roundsRecent.
	Recent []Round `json:"recent"`
}

// roundsRecent is how many rounds ItemRounds lists at most.
const roundsRecent = 10

// completeRoundIn finishes the round of recurring item it, done now: the
// round is kept, and the item comes back scheduled for its next time (see
// Repeat.After): on its schedule, the first time after both its round and
// now, so finishing early does not bring the same round back; counted from
// done, the interval after now. When the repeat ends there, past its last
// day or its count of rounds, the item is done, keeping its rule to tell.
func completeRoundIn(tx *sql.Tx, it Item, now int64) error {
	rule, err := ParseRepeat(it.Repeat, time.UnixMilli(it.ScheduledAt))
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO item_rounds (item_id, due_at, started_at, done_at) VALUES (?, ?, ?, ?)`,
		it.ID, it.ScheduledAt, it.StartedAt, now); err != nil {
		return err
	}
	next := rule.After(time.UnixMilli(it.ScheduledAt), time.UnixMilli(now))
	if rule.Count > 0 && !next.IsZero() {
		n, err := ruleRoundsIn(tx, it.ID, rule)
		if err != nil {
			return err
		}
		if n >= rule.Count {
			next = time.Time{}
		}
	}
	if next.IsZero() {
		_, err = tx.Exec(`UPDATE items SET status = 'done', done_at = ?, done_with = NULL, scheduled_at = NULL, reminded_at = NULL,
				updated_at = ? WHERE id = ?`, now, now, it.ID)
		return err
	}
	_, err = tx.Exec(`UPDATE items SET status = 'scheduled', scheduled_at = ?, reminded_at = NULL, started_at = NULL, done_at = NULL, done_with = NULL,
			updated_at = ? WHERE id = ?`, next.UnixMilli(), now, it.ID)
	return err
}

// UndoRound takes back the last round recurring item id finished: it goes
// back to the time of that round, doing again when the round was started.
func (s *Store) UndoRound(id int64) (Item, error) {
	return s.updateItem(id, func(tx *sql.Tx, it Item) error {
		if it.Repeat == "" {
			return userErr("这一条不是循环的改进点")
		}
		var (
			roundID int64
			r       Round
		)
		err := tx.QueryRow(`SELECT id, due_at, started_at, done_at FROM item_rounds WHERE item_id = ? ORDER BY done_at DESC, id DESC LIMIT 1`, id).
			Scan(&roundID, &r.DueAt, &r.StartedAt, &r.DoneAt)
		if errors.Is(err, sql.ErrNoRows) {
			return userErr("还没有完成过")
		}
		if err != nil {
			return err
		}
		return undoRoundIn(tx, it, roundID, r, s.millis())
	})
}

// undoRoundIn puts item it back as it was before round r, kept as roundID,
// and forgets the round. Gone past, the round is not reminded again.
func undoRoundIn(tx *sql.Tx, it Item, roundID int64, r Round, now int64) error {
	status := StatusScheduled
	if r.StartedAt > 0 {
		status = StatusDoing
	}
	due := r.DueAt
	if due <= 0 {
		due = it.ScheduledAt
	}
	var reminded any
	if due <= now {
		reminded = now
	}
	if _, err := tx.Exec(`DELETE FROM item_rounds WHERE id = ?`, roundID); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE items SET status = ?, scheduled_at = ?, started_at = ?, reminded_at = ?, done_at = NULL, done_with = NULL, updated_at = ? WHERE id = ?`,
		status, due, nullable(r.StartedAt), reminded, now, it.ID)
	return err
}

// ItemRounds returns the rounds item id has done.
func (s *Store) ItemRounds(id int64) (Rounds, error) {
	it, err := s.Item(id)
	if err != nil {
		return Rounds{}, err
	}
	out, err := roundsIn(s.conn(), id)
	if err != nil || it.Repeat == "" {
		return out, err
	}
	if rule, perr := ParseRepeat(it.Repeat, time.UnixMilli(it.ScheduledAt)); perr == nil {
		out.ThisRule, err = ruleRoundsIn(s.conn(), id, rule)
	}
	return out, err
}

// ruleRoundsIn counts the rounds of item id that rule counts: those due
// since it started, or not known when.
func ruleRoundsIn(q interface {
	QueryRow(query string, args ...any) *sql.Row
}, id int64, rule Repeat) (int, error) {
	var n int
	err := q.QueryRow(`SELECT COUNT(*) FROM item_rounds WHERE item_id = ? AND (due_at >= ? OR due_at = 0)`,
		id, rule.Start.UnixMilli()).Scan(&n)
	return n, err
}

func roundsIn(q interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}, id int64) (Rounds, error) {
	out := Rounds{Recent: []Round{}}
	if err := q.QueryRow(`SELECT COUNT(*) FROM item_rounds WHERE item_id = ?`, id).Scan(&out.Total); err != nil {
		return out, err
	}
	rows, err := q.Query(`SELECT due_at, started_at, done_at FROM item_rounds WHERE item_id = ? ORDER BY done_at DESC, id DESC LIMIT ?`, id, roundsRecent)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Round
		if err := rows.Scan(&r.DueAt, &r.StartedAt, &r.DoneAt); err != nil {
			return out, err
		}
		out.Recent = append(out.Recent, r)
	}
	return out, rows.Err()
}

const dueItemSelect = `SELECT i.id, i.project_id, COALESCE(i.parent_id, 0), COALESCE(i.module_id, 0), i.type, i.status, i.title, '', i.deeplink,
	i.sort_order, i.created_at, COALESCE(i.started_at, 0), COALESCE(i.done_at, 0), COALESCE(i.done_with, 0),
	COALESCE(i.scheduled_at, 0), COALESCE(i.reminded_at, 0), COALESCE(i.repeat_rule, ''), i.updated_at,
	p.name, p.org_id, COALESCE(o.name, '')
	FROM items i
	JOIN projects p ON p.id = i.project_id
	LEFT JOIN orgs o ON o.id = p.org_id`

func scanDueItem(row scanner) (DueItem, error) {
	var d DueItem
	it := &d.Item
	err := row.Scan(&it.ID, &it.ProjectID, &it.ParentID, &it.ModuleID, &it.Type, &it.Status, &it.Title, &it.Note, &it.Deeplink,
		&it.SortOrder, &it.CreatedAt, &it.StartedAt, &it.DoneAt, &it.DoneWith,
		&it.ScheduledAt, &it.RemindedAt, &it.Repeat, &it.UpdatedAt,
		&d.ProjectName, &d.OrgID, &d.OrgName)
	return d, err
}

func queryDueItems(q interface {
	Query(query string, args ...any) (*sql.Rows, error)
}, query string, args ...any) ([]DueItem, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DueItem{}
	for rows.Next() {
		d, err := scanDueItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DueItems returns every scheduled item across all organizations whose
// scheduled_at is at or before now, soonest first. Notes are omitted.
func (s *Store) DueItems() ([]DueItem, error) {
	now := s.millis()
	return queryDueItems(s.conn(), dueItemSelect+`
		WHERE i.status = 'scheduled' AND i.scheduled_at IS NOT NULL AND i.scheduled_at <= ?
		ORDER BY i.scheduled_at ASC, i.id ASC`, now)
}

// ClaimDueItems finds every scheduled item whose scheduled_at has arrived
// and has not yet been reminded for that scheduled_at, stamps reminded_at
// with now in one transaction, and returns those newly due items.
func (s *Store) ClaimDueItems() ([]DueItem, error) {
	var claimed []DueItem
	err := s.inTx(func(tx *sql.Tx) error {
		now := s.millis()
		var err error
		claimed, err = queryDueItems(tx, dueItemSelect+`
			WHERE i.status = 'scheduled'
				AND i.scheduled_at IS NOT NULL
				AND i.scheduled_at <= ?
				AND (i.reminded_at IS NULL OR i.reminded_at < i.scheduled_at)
			ORDER BY i.scheduled_at ASC, i.id ASC`, now)
		if err != nil {
			return err
		}
		for i := range claimed {
			if _, err := tx.Exec(`UPDATE items SET reminded_at = ? WHERE id = ?`, now, claimed[i].Item.ID); err != nil {
				return err
			}
			claimed[i].Item.RemindedAt = now
		}
		return nil
	})
	return claimed, err
}

// nullableText is NULL for "", as a column of no text takes it.
func nullableText(v string) any {
	if v == "" {
		return nil
	}
	return v
}
