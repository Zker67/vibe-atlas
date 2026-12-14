package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestParseRepeat(t *testing.T) {
	// 2026-12-16 is a Wednesday.
	at := time.Date(2026, 12, 16, 9, 30, 0, 0, time.Local)
	cases := []struct{ in, label string }{
		// The rules of 0.14.0.
		{"daily", "每天 09:30"},
		{" Weekdays@18:05 ", "工作日 18:05"},
		{"weekly", "每周三 09:30"},
		{"weekly:4,1,4", "每周一、周四 09:30"},
		{"weekly:1,2,3,4,5,6,7@07:00", "每天 07:00"},
		{"monthly", "每月 16 号 09:30"},
		{"monthly:31@20:30", "每月 31 号 20:30"},
		// The shorthand.
		{"every:3h", "每 3 小时"},
		{"every:1h", "每小时"},
		{"every:2h:09:00-18:00@09:30", "每 2 小时，09:00–18:00 之间"},
		{"every:1d:workdays@08:00", "工作日 08:00"},
		{"every:2d:workdays@08:00", "每 2 天（只在工作日）08:00"},
		{"every:2d", "每 2 天 09:30"},
		{"every:2w:1,4@09:00", "每 2 周的周一、周四 09:00"},
		{"every:1m:last@20:00", "每月最后一天 20:00"},
		{"every:1m:3fri@20:00", "每月第 3 个周五 20:00"},
		{"every:3m:lastfri@20:00", "每 3 个月的最后一个周五 20:00"},
		{"every:2m:15", "每 2 个月的 15 号 09:30"},
		{"every:3d@09:00 after-done", "完成后过 3 天 09:00"},
		{"every:2h after-done", "完成后过 2 小时"},
		{"every:2w:1 until:2027-03-01 count:10", "每 2 周的周一 09:30，到 2027年3月1日，共 10 次"},
		// RRULE.
		{"FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0", "每 2 周的周一、周四 09:00"},
		{"freq=monthly;byday=-1fr;byhour=20;byminute=0", "每月最后一个周五 20:00"},
		{"FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR", "工作日 09:30"},
		{"FREQ=HOURLY;INTERVAL=4;X-WINDOW=0800-2200;DTSTART=20261216T080000", "每 4 小时，08:00–22:00 之间"},
		{"FREQ=MONTHLY;BYMONTHDAY=-1;UNTIL=20271231;COUNT=3;BYHOUR=18;BYMINUTE=0", "每月最后一天 18:00，到 2027年12月31日，共 3 次"},
	}
	for _, c := range cases {
		r, err := ParseRepeat(c.in, at)
		if err != nil {
			t.Fatalf("ParseRepeat(%q): %v", c.in, err)
		}
		if r.Label() != c.label {
			t.Errorf("ParseRepeat(%q).Label() = %q, want %q", c.in, r.Label(), c.label)
		}
		// Kept and read again, it is the same rule.
		again, err := ParseRepeat(r.String(), time.Time{})
		if err != nil || again.String() != r.String() || again.Label() != c.label {
			t.Errorf("ParseRepeat(%q) again = %q, %v; was %q", r.String(), again.String(), err, r.String())
		}
	}
	if got := must(ParseRepeat("every:2w:1,4@09:00", at)).String(); got != "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0930" {
		t.Errorf("String = %q", got)
	}
	for _, bad := range []string{
		"", "hourly", "daily:1", "weekly:0", "weekly:8", "weekly:", "monthly:32", "monthly:1,2", "daily@24:00", "daily@9", "off",
		"every:0d", "every:24h", "every:100d", "every:13m", "every:2x", "every:1d:mon", "every:1h:9-18", "every:1w:9",
		"every:2d until:tomorrow", "every:2d count:x", "every:2d count:1000", "every:2d whatever",
		"FREQ=YEARLY", "FREQ=DAILY;BYSETPOS=1", "FREQ=MONTHLY;BYDAY=5FR", "FREQ=DAILY;BYDAY=MO", "BYDAY=MO", "FREQ=DAILY;X-AFTER=START",
	} {
		if _, err := ParseRepeat(bad, at); err == nil {
			t.Errorf("ParseRepeat(%q) should fail", bad)
		}
	}
	if RepeatLabel("") != "" || RepeatLabel("weekdays@08:00") != "工作日 08:00" || RepeatLabel("nonsense") != "" {
		t.Error("RepeatLabel")
	}
}

func TestRepeatNext(t *testing.T) {
	d := func(y int, m time.Month, day, h, min int) time.Time {
		return time.Date(y, m, day, h, min, 0, 0, time.Local)
	}
	rule := func(text string) Repeat { return must(ParseRepeat(text, time.Time{})) }
	cases := []struct {
		rule        string
		after, want time.Time
	}{
		{"FREQ=DAILY;BYHOUR=9;BYMINUTE=0;DTSTART=20261201T0900", d(2026, 12, 16, 8, 59), d(2026, 12, 16, 9, 0)},
		{"FREQ=DAILY;BYHOUR=9;BYMINUTE=0;DTSTART=20261201T0900", d(2026, 12, 16, 9, 0), d(2026, 12, 17, 9, 0)},
		{"FREQ=DAILY;BYHOUR=9;BYMINUTE=0;DTSTART=20261201T0900", d(2026, 12, 31, 23, 0), d(2027, 1, 1, 9, 0)},
		// Before it starts, it waits for its start.
		{"FREQ=DAILY;BYHOUR=9;BYMINUTE=0;DTSTART=20261220T0900", d(2026, 12, 16, 12, 0), d(2026, 12, 20, 9, 0)},
		// Every 2 days, on the phase of its start.
		{"FREQ=DAILY;INTERVAL=2;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900", d(2026, 12, 16, 9, 0), d(2026, 12, 18, 9, 0)},
		{"FREQ=DAILY;INTERVAL=2;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900", d(2027, 1, 1, 10, 0), d(2027, 1, 3, 9, 0)},
		// Friday evening: the next weekday is Monday.
		{"FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR;BYHOUR=9;BYMINUTE=0;DTSTART=20261201T0900", d(2026, 12, 18, 20, 0), d(2026, 12, 21, 9, 0)},
		// Every 2 weeks from Wednesday 12-16: that week's Thursday, then the Monday two weeks on.
		{"FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900", d(2026, 12, 16, 12, 0), d(2026, 12, 17, 9, 0)},
		{"FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900", d(2026, 12, 17, 9, 0), d(2026, 12, 28, 9, 0)},
		{"FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900", d(2026, 12, 28, 9, 0), d(2026, 12, 31, 9, 0)},
		{"FREQ=WEEKLY;BYDAY=SU;BYHOUR=21;BYMINUTE=0;DTSTART=20261216T0900", d(2026, 12, 16, 12, 0), d(2026, 12, 20, 21, 0)},
		// Every 3 hours from 09:30; in 09:00–18:00 only, the night is skipped.
		{"FREQ=HOURLY;INTERVAL=3;DTSTART=20261216T0930", d(2026, 12, 16, 10, 0), d(2026, 12, 16, 12, 30)},
		{"FREQ=HOURLY;INTERVAL=3;X-WINDOW=0900-1800;DTSTART=20261216T0930", d(2026, 12, 16, 17, 0), d(2026, 12, 17, 9, 30)},
		{"FREQ=HOURLY;X-WINDOW=2200-0600;DTSTART=20261216T0000", d(2026, 12, 16, 7, 0), d(2026, 12, 16, 22, 0)},
		// The 31st falls on the last day of shorter months.
		{"FREQ=MONTHLY;BYMONTHDAY=31;BYHOUR=20;BYMINUTE=0;DTSTART=20270101T2000", d(2027, 1, 31, 20, 0), d(2027, 2, 28, 20, 0)},
		{"FREQ=MONTHLY;BYMONTHDAY=31;BYHOUR=20;BYMINUTE=0;DTSTART=20270101T2000", d(2028, 2, 1, 0, 0), d(2028, 2, 29, 20, 0)},
		{"FREQ=MONTHLY;BYMONTHDAY=-1;BYHOUR=20;BYMINUTE=0;DTSTART=20270101T2000", d(2027, 4, 1, 0, 0), d(2027, 4, 30, 20, 0)},
		// 2027-01-01 is a Friday: the third is the 15th; February's is the 19th.
		{"FREQ=MONTHLY;BYDAY=3FR;BYHOUR=20;BYMINUTE=0;DTSTART=20261216T2000", d(2027, 1, 1, 0, 0), d(2027, 1, 15, 20, 0)},
		{"FREQ=MONTHLY;BYDAY=3FR;BYHOUR=20;BYMINUTE=0;DTSTART=20261216T2000", d(2027, 1, 15, 20, 0), d(2027, 2, 19, 20, 0)},
		{"FREQ=MONTHLY;BYDAY=-1FR;BYHOUR=20;BYMINUTE=0;DTSTART=20261216T2000", d(2027, 1, 1, 0, 0), d(2027, 1, 29, 20, 0)},
		// Every 3 months from the 15th of December.
		{"FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=15;BYHOUR=8;BYMINUTE=0;DTSTART=20261215T0800", d(2026, 12, 15, 10, 0), d(2027, 3, 15, 8, 0)},
	}
	for _, c := range cases {
		if got := rule(c.rule).Next(c.after); !got.Equal(c.want) {
			t.Errorf("%s after %v = %v, want %v", c.rule, c.after, got, c.want)
		}
	}
	// Past its last day, it does not come back.
	until := rule("FREQ=DAILY;BYHOUR=9;BYMINUTE=0;UNTIL=20261217;DTSTART=20261201T0900")
	if got := until.Next(d(2026, 12, 16, 10, 0)); !got.Equal(d(2026, 12, 17, 9, 0)) {
		t.Errorf("until, last = %v", got)
	}
	if got := until.Next(d(2026, 12, 17, 9, 0)); !got.IsZero() {
		t.Errorf("until, past = %v", got)
	}
	// Counted from done: the interval after it.
	afterDone := []struct {
		rule       string
		done, want time.Time
	}{
		{"every:3d@09:00 after-done", d(2026, 12, 16, 15, 0), d(2026, 12, 19, 9, 0)},
		{"every:2h after-done", d(2026, 12, 16, 10, 7), d(2026, 12, 16, 12, 7)},
		{"every:1w@09:00 after-done", d(2026, 12, 16, 15, 0), d(2026, 12, 23, 9, 0)},
		{"every:1m@09:00 after-done", d(2027, 1, 31, 15, 0), d(2027, 2, 28, 9, 0)},
	}
	for _, c := range afterDone {
		if got := must(ParseRepeat(c.rule, d(2026, 12, 1, 9, 0))).After(time.Time{}, c.done); !got.Equal(c.want) {
			t.Errorf("%s done %v = %v, want %v", c.rule, c.done, got, c.want)
		}
	}
	// First: on or after the time set, never before now.
	first := func(text string, at, now time.Time) time.Time { return must(ParseRepeat(text, at)).First(at, now) }
	if got := first("every:1w:1,4", d(2026, 12, 16, 9, 0), d(2026, 12, 16, 8, 0)); !got.Equal(d(2026, 12, 17, 9, 0)) {
		t.Errorf("first weekly = %v", got)
	}
	if got := first("every:1d", d(2026, 12, 16, 9, 0), d(2026, 12, 16, 8, 0)); !got.Equal(d(2026, 12, 16, 9, 0)) {
		t.Errorf("first daily = %v", got)
	}
	if got := first("every:1d", d(2026, 12, 15, 9, 0), d(2026, 12, 16, 10, 0)); !got.Equal(d(2026, 12, 17, 9, 0)) {
		t.Errorf("first gone by = %v", got)
	}
	if got := first("every:2d after-done", d(2026, 12, 15, 9, 0), d(2026, 12, 16, 10, 0)); !got.Equal(d(2026, 12, 18, 9, 0)) {
		t.Errorf("first after done, gone by = %v", got)
	}
	if got := first("every:1d until:2026-12-10", d(2026, 12, 16, 9, 0), d(2026, 12, 16, 8, 0)); !got.IsZero() {
		t.Errorf("first past until = %v", got)
	}
}

func TestRecurringItemRounds(t *testing.T) {
	s, _ := newStore(t)
	now := time.Date(2026, 12, 16, 8, 0, 0, 0, time.Local) // Wednesday
	s.SetClock(func() time.Time { return now })
	ms := func(t time.Time) int64 { return t.UnixMilli() }
	at := func(day, h, min int) int64 { return ms(time.Date(2026, 12, day, h, min, 0, 0, time.Local)) }

	p := must(s.CreateProject("循环"))
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "看周报"}))

	// Weekly on Monday and Thursday, set from Wednesday 09:00: first due Thursday.
	it = must(s.ScheduleItemRepeat(it.ID, at(16, 9, 0), "weekly:1,4"))
	if it.Status != StatusScheduled || RepeatLabel(it.Repeat) != "每周一、周四 09:00" || it.ScheduledAt != at(17, 9, 0) {
		t.Fatalf("scheduled = %+v", it)
	}

	// Done early, before its time: the next round, not the same one.
	it = must(s.SetItemStatus(it.ID, StatusDone))
	if it.Status != StatusScheduled || it.ScheduledAt != at(21, 9, 0) || it.DoneAt != 0 || it.Repeat == "" {
		t.Fatalf("after early round = %+v", it)
	}
	rounds := must(s.ItemRounds(it.ID))
	if rounds.Total != 1 || rounds.Recent[0].DueAt != at(17, 9, 0) || rounds.Recent[0].DoneAt != ms(now) {
		t.Fatalf("rounds = %+v", rounds)
	}

	// Snoozed, the round moves and the rule stays.
	it = must(s.SnoozeItem(it.ID, at(21, 9, 15)))
	if it.ScheduledAt != at(21, 9, 15) || RepeatLabel(it.Repeat) != "每周一、周四 09:00" {
		t.Fatalf("snoozed = %+v", it)
	}

	// Started late, on Tuesday: doing keeps the round's time; done, the
	// next comes after now.
	now = time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	it = must(s.SetItemStatus(it.ID, StatusDoing))
	if it.Status != StatusDoing || it.ScheduledAt != at(21, 9, 15) || it.Repeat == "" || it.StartedAt != ms(now) {
		t.Fatalf("doing = %+v", it)
	}
	started := it.StartedAt
	now = now.Add(time.Hour)
	it = must(s.SetItemStatus(it.ID, StatusDone))
	if it.Status != StatusScheduled || it.ScheduledAt != at(24, 9, 0) || it.StartedAt != 0 {
		t.Fatalf("after late round = %+v", it)
	}
	rounds = must(s.ItemRounds(it.ID))
	if rounds.Total != 2 || rounds.Recent[0].StartedAt != started || rounds.Recent[0].DueAt != at(21, 9, 15) {
		t.Fatalf("rounds = %+v", rounds)
	}

	// Undone, the round comes back as it was: doing, since it had started,
	// and not reminded again, its time gone.
	it = must(s.UndoRound(it.ID))
	if it.Status != StatusDoing || it.ScheduledAt != at(21, 9, 15) || it.StartedAt != started || it.RemindedAt == 0 {
		t.Fatalf("undone = %+v", it)
	}
	if must(s.ItemRounds(it.ID)).Total != 1 {
		t.Fatal("undone round still counted")
	}

	// Rescheduled without a rule, it is due once; with one, recurring again.
	it = must(s.ScheduleItemRepeat(it.ID, at(28, 9, 0), ""))
	if it.Repeat != "" || it.ScheduledAt != at(28, 9, 0) {
		t.Fatalf("once = %+v", it)
	}
	it = must(s.ScheduleItemRepeat(it.ID, at(28, 9, 0), "daily"))
	if RepeatLabel(it.Repeat) != "每天 09:00" {
		t.Fatalf("daily = %+v", it)
	}
	it = must(s.ScheduleItemRepeat(it.ID, at(28, 9, 0), RepeatOff))
	if it.Repeat != "" {
		t.Fatalf("off = %+v", it)
	}

	// A time gone by starts at the next of the rule after now.
	it = must(s.ScheduleItemRepeat(it.ID, at(22, 9, 0), "daily"))
	if it.ScheduledAt != at(23, 9, 0) {
		t.Fatalf("past start = %+v", it)
	}

	// Back to do, or unscheduled, it no longer recurs.
	it = must(s.SetItemStatus(it.ID, StatusTodo))
	if it.Repeat != "" || it.ScheduledAt != 0 {
		t.Fatalf("todo = %+v", it)
	}
	it = must(s.ScheduleItemRepeat(it.ID, at(28, 9, 0), "daily"))
	it = must(s.UnscheduleItem(it.ID))
	if it.Status != StatusTodo || it.Repeat != "" {
		t.Fatalf("unscheduled = %+v", it)
	}
	if _, err := s.UndoRound(it.ID); err == nil {
		t.Fatal("UndoRound of an item not recurring should fail")
	}

	// Plain done, not recurring, is done.
	it = must(s.SetItemStatus(it.ID, StatusDone))
	if it.Status != StatusDone {
		t.Fatalf("done = %+v", it)
	}
}

func TestRecurringItemsAndChildren(t *testing.T) {
	s, _ := newStore(t)
	now := time.Date(2026, 12, 16, 8, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })
	p := must(s.CreateProject("父子"))
	due := now.Add(time.Hour).UnixMilli()

	// A recurring parent finishes its round alone.
	parent := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "每日站会", Status: StatusScheduled, ScheduledAt: due, Repeat: "daily"}))
	if RepeatLabel(parent.Repeat) != "每天 09:00" || parent.ScheduledAt != due {
		t.Fatalf("created = %+v", parent)
	}
	child := must(s.CreateItem(NewItem{ProjectID: p.ID, ParentID: parent.ID, Title: "准备要点"}))
	must(s.SetItemStatus(parent.ID, StatusDone))
	if c := must(s.Item(child.ID)); c.Status != StatusTodo {
		t.Fatalf("child of a recurring round = %+v", c)
	}

	// A recurring child is not carried along by its parent.
	top := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "大任务"}))
	sub := must(s.CreateItem(NewItem{ProjectID: p.ID, ParentID: top.ID, Title: "每天检查", Status: StatusScheduled, ScheduledAt: due, Repeat: "daily"}))
	must(s.SetItemStatus(top.ID, StatusDone))
	if c := must(s.Item(sub.ID)); c.Status != StatusScheduled || c.Repeat == "" {
		t.Fatalf("recurring child = %+v", c)
	}

	// A repeat goes only with a time.
	if _, err := s.CreateItem(NewItem{ProjectID: p.ID, Title: "x", Repeat: "daily"}); err == nil {
		t.Fatal("repeat without schedule should fail")
	}
	if _, err := s.CreateItem(NewItem{ProjectID: p.ID, Title: "x", Status: StatusScheduled, ScheduledAt: due, Repeat: "yearly"}); err == nil {
		t.Fatal("unknown repeat should fail")
	}
}

func TestRecurringItemTrash(t *testing.T) {
	s, _ := newStore(t)
	now := time.Date(2026, 12, 16, 8, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })
	p := must(s.CreateProject("回收"))
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "月报", Status: StatusScheduled, ScheduledAt: now.Add(time.Hour).UnixMilli(), Repeat: "monthly:31"}))
	must(s.SetItemStatus(it.ID, StatusDone))
	now = now.Add(time.Minute)
	it = must(s.SetItemStatus(it.ID, StatusDone))

	batch := must(s.TrashItems([]int64{it.ID}))
	entries := must(s.Trash())
	if len(entries) != 1 || entries[0].Item.Repeat != it.Repeat {
		t.Fatalf("trash = %+v", entries)
	}
	back := must(s.RestoreBatch(batch))
	if len(back) != 1 || back[0].Repeat != it.Repeat || back[0].ScheduledAt != it.ScheduledAt || back[0].Status != StatusScheduled {
		t.Fatalf("restored = %+v", back)
	}
	if r := must(s.ItemRounds(back[0].ID)); r.Total != 2 {
		t.Fatalf("restored rounds = %+v", r)
	}

	// Deleted for good, its rounds go with it.
	must(s.TrashItems([]int64{it.ID}))
	for _, e := range must(s.Trash()) {
		if err := s.PurgeTrash([]int64{e.ID}); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := s.conn().QueryRow(`SELECT COUNT(*) FROM item_rounds`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rounds left = %d, %v", n, err)
	}
}

func TestMigration14AddsRepeat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v14.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	for v := 0; v < 14; v++ {
		if rebuilds[v] {
			if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(migrations[v]); err != nil {
			t.Fatalf("migration %d: %v", v, err)
		}
		if rebuilds[v] {
			if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, 14)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO projects (id, name, sort_order, created_at, updated_at, org_id, stage, stage_at, kind)
		VALUES (10, '老项目', 1, 1000, 1000, 1, 'developing', 1000, 'project')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO items (id, project_id, type, status, title, sort_order, created_at, updated_at, scheduled_at)
		VALUES (1, 10, 'improve', 'scheduled', '老定时', 1, 1000, 1000, 5000)`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s := must(Open(path))
	defer s.Close()
	if v := must(s.Version()); v != schemaVersion {
		t.Fatalf("version = %d, want %d", v, schemaVersion)
	}
	it := must(s.Item(1))
	if it.Repeat != "" || it.ScheduledAt != 5000 {
		t.Fatalf("migrated = %+v", it)
	}
	batch := must(s.TrashItems([]int64{1}))
	if back := must(s.RestoreBatch(batch)); len(back) != 1 || back[0].ScheduledAt != 5000 {
		t.Fatalf("restored = %+v", back)
	}
}

func TestRecurringItemBackFromDoing(t *testing.T) {
	s, _ := newStore(t)
	now := time.Date(2026, 12, 16, 8, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })
	p := must(s.CreateProject("退回"))
	due := now.Add(time.Hour).UnixMilli()
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "晨读", Status: StatusScheduled, ScheduledAt: due, Repeat: "daily"}))
	must(s.SetItemStatus(it.ID, StatusDoing))
	// Back to scheduled, it waits for its round again, not started.
	it = must(s.SetItemStatus(it.ID, StatusScheduled))
	if it.Status != StatusScheduled || it.ScheduledAt != due || it.StartedAt != 0 || RepeatLabel(it.Repeat) != "每天 09:00" {
		t.Fatalf("back = %+v", it)
	}
	must(s.SetItemStatus(it.ID, StatusDone))
	if r := must(s.ItemRounds(it.ID)); r.Total != 1 || r.Recent[0].StartedAt != 0 {
		t.Fatalf("rounds = %+v", r)
	}
}

func TestRecurringItemEnds(t *testing.T) {
	s, _ := newStore(t)
	now := time.Date(2026, 12, 16, 8, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })
	p := must(s.CreateProject("结束"))
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local).UnixMilli()

	// Twice, then done for good.
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "两次", Status: StatusScheduled, ScheduledAt: at, Repeat: "every:1d count:2"}))
	it = must(s.SetItemStatus(it.ID, StatusDone))
	if it.Status != StatusScheduled {
		t.Fatalf("first round = %+v", it)
	}
	if r := must(s.ItemRounds(it.ID)); r.Total != 1 || r.ThisRule != 1 {
		t.Fatalf("rounds = %+v", r)
	}
	// Set again as it is, its start included, it keeps its count; a new rule starts it over.
	it = must(s.ScheduleItemRepeat(it.ID, it.ScheduledAt, it.Repeat))
	if r := must(s.ItemRounds(it.ID)); r.ThisRule != 1 {
		t.Fatalf("rounds, set again = %+v", r)
	}
	again := must(s.ScheduleItemRepeat(it.ID, it.ScheduledAt, "every:1d count:3"))
	if r := must(s.ItemRounds(again.ID)); r.Total != 1 || r.ThisRule != 0 {
		t.Fatalf("rounds, new rule = %+v", r)
	}
	it = must(s.ScheduleItemRepeat(it.ID, it.ScheduledAt, it.Repeat))
	it = must(s.SetItemStatus(it.ID, StatusDone))
	if it.Status != StatusDone || it.DoneAt == 0 || it.ScheduledAt != 0 || it.Repeat == "" {
		t.Fatalf("last round = %+v", it)
	}
	// The last round taken back, it recurs again.
	it = must(s.UndoRound(it.ID))
	if it.Status != StatusScheduled || it.DoneAt != 0 || it.ScheduledAt == 0 {
		t.Fatalf("last round undone = %+v", it)
	}
	it = must(s.SetItemStatus(it.ID, StatusDone))
	// Reopened, it is an item like any other.
	it = must(s.ReopenItem(it.ID))
	if it.Status != StatusTodo || it.Repeat != "" {
		t.Fatalf("reopened = %+v", it)
	}

	// Past its last day, done.
	until := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "到 17 号", Status: StatusScheduled, ScheduledAt: at, Repeat: "every:1d until:2026-12-17"}))
	until = must(s.SetItemStatus(until.ID, StatusDone)) // the 16th: next the 17th
	if until.Status != StatusScheduled || until.ScheduledAt != time.Date(2026, 12, 17, 9, 0, 0, 0, time.Local).UnixMilli() {
		t.Fatalf("until, first = %+v", until)
	}
	until = must(s.SetItemStatus(until.ID, StatusDone))
	if until.Status != StatusDone {
		t.Fatalf("until, last = %+v", until)
	}
	// A rule that never comes is refused.
	if _, err := s.CreateItem(NewItem{ProjectID: p.ID, Title: "过期", Status: StatusScheduled, ScheduledAt: at, Repeat: "every:1d until:2026-12-01"}); err == nil {
		t.Fatal("a repeat that ended before it starts should fail")
	}

	// Counted from done: three days after it was done.
	ad := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "按完成", Status: StatusScheduled, ScheduledAt: at, Repeat: "every:3d after-done"}))
	if ad.ScheduledAt != at {
		t.Fatalf("after done, first = %+v", ad)
	}
	now = time.Date(2026, 12, 20, 15, 0, 0, 0, time.Local)
	ad = must(s.SetItemStatus(ad.ID, StatusDone))
	if ad.ScheduledAt != time.Date(2026, 12, 23, 9, 0, 0, 0, time.Local).UnixMilli() {
		t.Fatalf("after done, next = %+v", ad)
	}
}

func TestOpenRewritesRepeatsOf014(t *testing.T) {
	s, path := newStore(t)
	p := must(s.CreateProject("旧规则"))
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local).UnixMilli()
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "周报", Status: StatusScheduled, ScheduledAt: at}))
	gone := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "坏规则", Status: StatusScheduled, ScheduledAt: at}))
	// As 0.14.0 kept them, before this version.
	for _, q := range []string{
		fmt.Sprintf(`UPDATE items SET repeat_rule = 'weekly:1,4@09:00' WHERE id = %d`, it.ID),
		fmt.Sprintf(`UPDATE items SET repeat_rule = 'yearly@09:00' WHERE id = %d`, gone.ID),
		`DELETE FROM settings WHERE key = 'repeatRulesRewritten'`,
	} {
		if _, err := s.conn().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	s2 := must(Open(path))
	defer s2.Close()
	got := must(s2.Item(it.ID))
	if got.Repeat != "FREQ=WEEKLY;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900" || got.ScheduledAt != at {
		t.Fatalf("rewritten = %+v", got)
	}
	if g := must(s2.Item(gone.ID)); g.Repeat != "" || g.Status != StatusScheduled {
		t.Fatalf("unreadable = %+v", g)
	}
}
