package main

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/Zker67/vibe-atlas/internal/store"
)

const (
	scheduleCheckInterval  = 15 * time.Second
	maxSingleNotifications = 3
	notifItemPrefix        = "item-due-"
	notifBatchID           = "item-due-batch"
)

// scheduler watches scheduled items in the background, raises desktop
// notifications and broadcasts ItemsDue when their time arrives, and routes
// clicks on those notifications back to the main window.
//
// Future extensions (recurring schedules or external AI coding automation
// triggers) hook into the same due dispatch point here.
type scheduler struct {
	app *app

	mu     sync.Mutex
	active map[int64]*mygo.Notification
	batch  *mygo.Notification
	closed bool

	wake chan struct{}
	stop chan struct{}
}

func newScheduler(a *app) *scheduler {
	return &scheduler{
		app:    a,
		active: map[int64]*mygo.Notification{},
		wake:   make(chan struct{}, 1),
		stop:   make(chan struct{}),
	}
}

func (s *scheduler) run(db *store.Store) {
	// Wait briefly so the window finishes painting before any startup catch-up
	// reminders appear, without delaying app launch.
	first := time.NewTimer(2 * time.Second)
	defer first.Stop()
	select {
	case <-first.C:
		s.check(db)
	case <-s.wake:
		s.check(db)
	case <-s.stop:
		return
	}

	ticker := time.NewTicker(scheduleCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.check(db)
		case <-s.wake:
			s.check(db)
		case <-s.stop:
			return
		}
	}
}

func (s *scheduler) triggerCheck() {
	if s == nil {
		return
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *scheduler) close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	close(s.stop)
	s.mu.Unlock()
}

func (s *scheduler) check(db *store.Store) {
	if db == nil {
		return
	}
	claimed, err := db.ClaimDueItems()
	if err != nil {
		log.Println("scheduler claim:", err)
		return
	}
	if len(claimed) == 0 {
		return
	}
	if s.app != nil && s.app.smokeReport == "" && mygo.NotificationsSupported() {
		s.notify(claimed)
	}
	_ = ItemsDue.Broadcast(claimed)
	if s.app != nil && s.app.atlas != nil {
		s.app.atlas.changed(0)
	}
}

func (s *scheduler) notify(items []store.DueItem) {
	optsList := formatDueNotifications(items)
	for i, opts := range optsList {
		n := mygo.NewNotification(opts)
		id := opts.ID
		n.OnClick(func() { s.handleClick(id) })
		if err := n.Show(); err != nil {
			log.Printf("notification %s: %v", id, err)
			continue
		}
		s.mu.Lock()
		if opts.ID == notifBatchID {
			s.batch = n
		} else if i < len(items) {
			s.active[items[i].Item.ID] = n
		}
		s.mu.Unlock()
	}
}

// dismiss closes any still-open desktop notification for the given item ids.
func (s *scheduler) dismiss(ids ...int64) {
	if s == nil || len(ids) == 0 {
		return
	}
	s.mu.Lock()
	var toClose []*mygo.Notification
	for _, id := range ids {
		if n, ok := s.active[id]; ok {
			toClose = append(toClose, n)
			delete(s.active, id)
		}
	}
	s.mu.Unlock()
	for _, n := range toClose {
		n.Close()
	}
}

// handleClick brings the main window to front and asks the page to focus the
// notified item (or the board's scheduled tab for a batched summary).
func (s *scheduler) handleClick(id string) {
	if s == nil || s.app == nil {
		return
	}
	target, ok := s.resolveClick(id)
	if !ok {
		return
	}
	s.app.showMain()
	_ = FocusDue.Broadcast(target)
}

func (s *scheduler) resolveClick(id string) (FocusTarget, bool) {
	if id == notifBatchID {
		return FocusTarget{BoardScheduled: true}, true
	}
	if !strings.HasPrefix(id, notifItemPrefix) {
		return FocusTarget{}, false
	}
	itemID, err := strconv.ParseInt(strings.TrimPrefix(id, notifItemPrefix), 10, 64)
	if err != nil || itemID <= 0 {
		return FocusTarget{}, false
	}
	if s.app == nil || s.app.atlas == nil {
		return FocusTarget{ItemID: itemID}, true
	}
	db, err := s.app.atlas.store()
	if err != nil {
		return FocusTarget{ItemID: itemID}, true
	}
	it, err := db.Item(itemID)
	if err != nil {
		return FocusTarget{BoardScheduled: true}, true
	}
	p, err := db.Project(it.ProjectID)
	if err != nil {
		return FocusTarget{ProjectID: it.ProjectID, ItemID: it.ID}, true
	}
	return FocusTarget{OrgID: p.OrgID, ProjectID: it.ProjectID, ItemID: it.ID}, true
}

// dueTitle is an item's title as a notification shows it: a recurring
// item's says its rule, as 「看周报（每周一 09:00）」.
func dueTitle(it store.Item) string {
	if label := store.RepeatLabel(it.Repeat); label != "" {
		return it.Title + "（" + label + "）"
	}
	return it.Title
}

// formatDueNotifications builds the desktop notifications to show for a batch
// of newly due items: one per item up to maxSingleNotifications, else one
// summary notification to avoid flooding the desktop on catch-up.
func formatDueNotifications(items []store.DueItem) []mygo.NotificationOptions {
	if len(items) == 0 {
		return nil
	}
	if len(items) <= maxSingleNotifications {
		out := make([]mygo.NotificationOptions, 0, len(items))
		for _, d := range items {
			out = append(out, mygo.NotificationOptions{
				ID:       fmt.Sprintf("%s%d", notifItemPrefix, d.Item.ID),
				Title:    "定时改进点已到时间",
				Subtitle: d.ProjectName,
				Body:     dueTitle(d.Item),
				Group:    "scheduled-items",
			})
		}
		return out
	}
	first := items[0].Item.Title
	second := items[1].Item.Title
	body := fmt.Sprintf("「%s」「%s」等 %d 条已到时间", first, second, len(items))
	return []mygo.NotificationOptions{
		{
			ID:    notifBatchID,
			Title: fmt.Sprintf("有 %d 条定时改进点已到时间", len(items)),
			Body:  body,
			Group: "scheduled-items",
		},
	}
}
