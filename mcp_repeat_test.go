package main

import (
	"strings"
	"testing"
	"time"

	"github.com/Zker67/vibe-atlas/internal/mcp"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// repeatV is an item as the tools give it, with its repeat.
type repeatV struct {
	ID          int64  `json:"id"`
	Status      string `json:"status"`
	ScheduledAt string `json:"scheduledAt"`
	Repeat      string `json:"repeat"`
	RepeatLabel string `json:"repeatLabel"`
}

func TestMCPRecurringItems(t *testing.T) {
	e := newMCPEnv(t, mcp.TierEdit)
	mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	at := time.Now().Add(time.Hour).Truncate(time.Minute)
	clock := at.Format("15:04")

	// Recurring needs the full tier.
	e.fails("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{
		{"title": "看周报", "status": "scheduled", "scheduledAt": at.Format(time.RFC3339), "repeat": "daily"},
	}}, "permission_denied")
	e.svc.SetTier(mcp.TierFull)

	var created struct{ Items []repeatV }
	e.ok("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{
		{"title": "看周报", "status": "scheduled", "scheduledAt": at.Format(time.RFC3339), "repeat": "daily"},
	}}, &created)
	if len(created.Items) != 1 || !strings.HasPrefix(created.Items[0].Repeat, "FREQ=DAILY;") || created.Items[0].RepeatLabel != "每天 "+clock {
		t.Fatalf("created = %+v", created.Items)
	}
	id := created.Items[0].ID
	e.fails("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{
		{"title": "坏规则", "status": "scheduled", "scheduledAt": at.Format(time.RFC3339), "repeat": "hourly"},
	}}, "循环的写法不对")

	// Lists show the rule.
	var list struct{ Items []repeatV }
	e.ok("list_items", map[string]any{"project": "规则恐怖", "status": []string{"scheduled"}}, &list)
	if len(list.Items) != 1 || list.Items[0].RepeatLabel != "每天 "+clock {
		t.Fatalf("list = %+v", list.Items)
	}

	// Done finishes the round: back to scheduled, the next day.
	var done struct {
		Items  []repeatV
		Rounds []string
	}
	e.ok("set_item_status", map[string]any{"ids": []int64{id}, "status": "done"}, &done)
	it := mustDo[store.Item](t)(e.db.Item(id))
	if it.Status != store.StatusScheduled || it.ScheduledAt != at.AddDate(0, 0, 1).UnixMilli() || it.Repeat == "" {
		t.Fatalf("after the round = %+v", it)
	}
	if len(done.Rounds) != 1 || !strings.Contains(done.Rounds[0], "已完成这一轮") {
		t.Fatalf("rounds = %+v", done.Rounds)
	}
	var got struct {
		Item   repeatV
		Rounds struct{ Total int }
	}
	e.ok("get_item", map[string]any{"id": id}, &got)
	if got.Rounds.Total != 1 || got.Item.Repeat == "" {
		t.Fatalf("get_item = %+v", got)
	}
	change := e.lastChange()
	if !strings.Contains(change.Text, "这一轮") {
		t.Fatalf("change text = %q", change.Text)
	}

	// Undone, the round comes back and is no longer counted.
	e.undo(change.ID)
	it = mustDo[store.Item](t)(e.db.Item(id))
	if it.Status != store.StatusScheduled || it.ScheduledAt != at.UnixMilli() || store.RepeatLabel(it.Repeat) != "每天 "+clock {
		t.Fatalf("after undo = %+v", it)
	}
	if r := mustDo[store.Rounds](t)(e.db.ItemRounds(id)); r.Total != 0 {
		t.Fatalf("rounds after undo = %+v", r)
	}

	// Rescheduled without repeat, it keeps recurring; with off, it stops.
	later := at.Add(30 * time.Minute)
	e.ok("set_item_status", map[string]any{"ids": []int64{id}, "status": "scheduled", "scheduledAt": later.Format(time.RFC3339)}, &done)
	if it = mustDo[store.Item](t)(e.db.Item(id)); store.RepeatLabel(it.Repeat) != "每天 "+clock || it.ScheduledAt != later.UnixMilli() {
		t.Fatalf("snoozed = %+v", it)
	}
	e.ok("set_item_status", map[string]any{"ids": []int64{id}, "status": "scheduled", "scheduledAt": later.Format(time.RFC3339), "repeat": "off"}, &done)
	if it = mustDo[store.Item](t)(e.db.Item(id)); it.Repeat != "" {
		t.Fatalf("off = %+v", it)
	}
	e.undo(e.lastChange().ID)
	if it = mustDo[store.Item](t)(e.db.Item(id)); store.RepeatLabel(it.Repeat) != "每天 "+clock {
		t.Fatalf("off undone = %+v", it)
	}

	// A rule goes with scheduled only; back to do ends it.
	e.fails("set_item_status", map[string]any{"ids": []int64{id}, "status": "doing", "repeat": "daily"}, "repeat")
	e.ok("set_item_status", map[string]any{"ids": []int64{id}, "status": "scheduled", "scheduledAt": at.Format(time.RFC3339), "repeat": "weekdays@08:30"}, &done)
	if len(done.Items) != 1 || done.Items[0].RepeatLabel != "工作日 08:30" {
		t.Fatalf("weekdays = %+v", done.Items)
	}
	e.ok("set_item_status", map[string]any{"ids": []int64{id}, "status": "todo"}, &done)
	if it = mustDo[store.Item](t)(e.db.Item(id)); it.Repeat != "" || it.Status != store.StatusTodo {
		t.Fatalf("todo = %+v", it)
	}

	// Every 2 weeks on Monday and Thursday, twice: the second round ends it.
	e.ok("set_item_status", map[string]any{"ids": []int64{id}, "status": "scheduled", "scheduledAt": at.Format(time.RFC3339), "repeat": "every:2w:1,4@09:00 count:2"}, &done)
	if len(done.Items) != 1 || done.Items[0].RepeatLabel != "每 2 周的周一、周四 09:00，共 2 次" {
		t.Fatalf("every 2 weeks = %+v", done.Items)
	}
	e.ok("set_item_status", map[string]any{"ids": []int64{id}, "status": "done"}, &done)
	e.ok("set_item_status", map[string]any{"ids": []int64{id}, "status": "done"}, &done)
	if it = mustDo[store.Item](t)(e.db.Item(id)); it.Status != store.StatusDone || len(done.Rounds) != 1 || !strings.Contains(done.Rounds[0], "循环结束") {
		t.Fatalf("last round = %+v, %+v", it, done.Rounds)
	}
	if text := e.lastChange().Text; !strings.Contains(text, "最后一轮") {
		t.Fatalf("change text = %q", text)
	}
	e.undo(e.lastChange().ID)
	if it = mustDo[store.Item](t)(e.db.Item(id)); it.Status != store.StatusScheduled || it.Repeat == "" {
		t.Fatalf("last round undone = %+v", it)
	}
	// RRULE goes too.
	e.ok("set_item_status", map[string]any{"ids": []int64{id}, "status": "scheduled", "scheduledAt": at.Format(time.RFC3339), "repeat": "FREQ=MONTHLY;BYDAY=-1FR;BYHOUR=20;BYMINUTE=0"}, &done)
	if len(done.Items) != 1 || done.Items[0].RepeatLabel != "每月最后一个周五 20:00" {
		t.Fatalf("rrule = %+v", done.Items)
	}
}
