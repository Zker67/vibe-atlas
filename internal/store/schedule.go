package store

import "database/sql"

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
// reminds the user again when at arrives.
func (s *Store) ScheduleItem(id, at int64) (Item, error) {
	if at <= 0 {
		return Item{}, userErr("请先设置有效的定时时间")
	}
	return s.updateItem(id, s.scheduleTx(at))
}

// ScheduleItems schedules each item in ids for at, in one transaction.
func (s *Store) ScheduleItems(ids []int64, at int64) ([]Item, error) {
	if at <= 0 {
		return nil, userErr("请先设置有效的定时时间")
	}
	return s.updateItems(ids, s.scheduleTx(at))
}

// SnoozeItem moves a scheduled (or any) item's reminder time to at and
// clears its reminded_at mark so it fires again at the new time.
func (s *Store) SnoozeItem(id, at int64) (Item, error) {
	return s.ScheduleItem(id, at)
}

// UnscheduleItem clears a scheduled item's timer and returns it to todo.
// Items in other statuses are returned as they are.
func (s *Store) UnscheduleItem(id int64) (Item, error) {
	return s.updateItem(id, func(tx *sql.Tx, it Item) error {
		if it.Status != StatusScheduled && it.ScheduledAt == 0 && it.RemindedAt == 0 {
			return nil
		}
		now := s.millis()
		if it.Status == StatusScheduled {
			_, err := tx.Exec(`UPDATE items SET status = 'todo', scheduled_at = NULL, reminded_at = NULL, updated_at = ? WHERE id = ?`, now, id)
			return err
		}
		_, err := tx.Exec(`UPDATE items SET scheduled_at = NULL, reminded_at = NULL, updated_at = ? WHERE id = ?`, now, id)
		return err
	})
}

func (s *Store) scheduleTx(at int64) func(tx *sql.Tx, it Item) error {
	return func(tx *sql.Tx, it Item) error {
		now := s.millis()
		if _, err := tx.Exec(`UPDATE items SET status = 'scheduled', scheduled_at = ?, reminded_at = NULL, done_at = NULL, done_with = NULL, updated_at = ? WHERE id = ?`,
			at, now, it.ID); err != nil {
			return err
		}
		if it.Status == StatusDone {
			return uncarryDone(tx, it.ID, now)
		}
		return nil
	}
}

const dueItemSelect = `SELECT i.id, i.project_id, COALESCE(i.parent_id, 0), COALESCE(i.module_id, 0), i.type, i.status, i.title, '', i.deeplink,
	i.sort_order, i.created_at, COALESCE(i.started_at, 0), COALESCE(i.done_at, 0), COALESCE(i.done_with, 0),
	COALESCE(i.scheduled_at, 0), COALESCE(i.reminded_at, 0), i.updated_at,
	p.name, p.org_id, COALESCE(o.name, '')
	FROM items i
	JOIN projects p ON p.id = i.project_id
	LEFT JOIN orgs o ON o.id = p.org_id`

func scanDueItem(row scanner) (DueItem, error) {
	var d DueItem
	it := &d.Item
	err := row.Scan(&it.ID, &it.ProjectID, &it.ParentID, &it.ModuleID, &it.Type, &it.Status, &it.Title, &it.Note, &it.Deeplink,
		&it.SortOrder, &it.CreatedAt, &it.StartedAt, &it.DoneAt, &it.DoneWith,
		&it.ScheduledAt, &it.RemindedAt, &it.UpdatedAt,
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
