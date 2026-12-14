package store

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// RepeatKind is how often a recurring item comes back.
type RepeatKind string

// The kinds of repeats.
const (
	RepeatDaily    RepeatKind = "daily"    // 每天
	RepeatWeekdays RepeatKind = "weekdays" // 工作日：周一到周五
	RepeatWeekly   RepeatKind = "weekly"   // 每周的某几天
	RepeatMonthly  RepeatKind = "monthly"  // 每月的某一天
)

// RepeatOff is what clears a repeat where one is given as text.
const RepeatOff = "off"

// repeatHelp lists the ways to write a repeat, for errors and descriptions.
const repeatHelp = "daily 每天、weekdays 工作日、weekly:1,4 每周一和周四（1–7 是周一到周日）、monthly:15 每月 15 号，可以在后面加 @09:00 指定时间"

// Repeat is the rule of a recurring item: the days it comes back on and the
// time of day, local time. Its text, as kept in items.repeat_rule, is
// kind[:days]@HH:MM, such as daily@09:00, weekly:1,4@09:00 or
// monthly:31@20:30.
type Repeat struct {
	Kind RepeatKind
	// Days are the weekdays of a weekly repeat, 1 (Monday) to 7 (Sunday),
	// in order; or the one day of the month of a monthly repeat, 1 to 31,
	// which the months without it take as their last day.
	Days   []int
	Hour   int
	Minute int
}

// ParseRepeat reads a repeat from its text. The parts left out are taken
// from at (local time): the time of day, the weekday of a weekly repeat and
// the day of a monthly one.
func ParseRepeat(text string, at time.Time) (Repeat, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	bad := func() (Repeat, error) {
		return Repeat{}, userErr("循环的写法不对：%s（可以是 %s）", text, repeatHelp)
	}
	if text == "" {
		return bad()
	}
	r := Repeat{Hour: at.Hour(), Minute: at.Minute()}
	rule, clock, timed := strings.Cut(text, "@")
	if timed {
		h, m, ok := parseClock(clock)
		if !ok {
			return bad()
		}
		r.Hour, r.Minute = h, m
	}
	kind, days, listed := strings.Cut(rule, ":")
	r.Kind = RepeatKind(strings.TrimSpace(kind))
	switch r.Kind {
	case RepeatDaily, RepeatWeekdays:
		if listed {
			return bad()
		}
	case RepeatWeekly:
		if !listed {
			r.Days = []int{weekday(at)}
			break
		}
		for _, f := range strings.Split(days, ",") {
			d, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil || d < 1 || d > 7 {
				return bad()
			}
			r.Days = append(r.Days, d)
		}
		slices.Sort(r.Days)
		r.Days = slices.Compact(r.Days)
	case RepeatMonthly:
		if !listed {
			r.Days = []int{at.Day()}
			break
		}
		d, err := strconv.Atoi(strings.TrimSpace(days))
		if err != nil || d < 1 || d > 31 {
			return bad()
		}
		r.Days = []int{d}
	default:
		return bad()
	}
	return r, nil
}

// parseClock reads HH:MM of 24 hours.
func parseClock(text string) (hour, minute int, ok bool) {
	h, m, found := strings.Cut(strings.TrimSpace(text), ":")
	if !found {
		return 0, 0, false
	}
	hour, err1 := strconv.Atoi(h)
	minute, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, 0, false
	}
	return hour, minute, true
}

// weekday is the day of the week of t, 1 (Monday) to 7 (Sunday).
func weekday(t time.Time) int {
	if d := int(t.Weekday()); d != 0 {
		return d
	}
	return 7
}

// String is the repeat's text, as kept.
func (r Repeat) String() string {
	var b strings.Builder
	b.WriteString(string(r.Kind))
	if len(r.Days) > 0 {
		b.WriteByte(':')
		for i, d := range r.Days {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.Itoa(d))
		}
	}
	fmt.Fprintf(&b, "@%02d:%02d", r.Hour, r.Minute)
	return b.String()
}

var weekdayNames = [...]string{"", "一", "二", "三", "四", "五", "六", "日"}

// Label says the repeat in words: 每天 09:00, 工作日 09:00, 每周一、周四
// 09:00, 每月 15 号 09:00.
func (r Repeat) Label() string {
	clock := fmt.Sprintf("%02d:%02d", r.Hour, r.Minute)
	switch r.Kind {
	case RepeatDaily:
		return "每天 " + clock
	case RepeatWeekdays:
		return "工作日 " + clock
	case RepeatWeekly:
		if len(r.Days) == 7 {
			return "每天 " + clock
		}
		names := make([]string, len(r.Days))
		for i, d := range r.Days {
			names[i] = "周" + weekdayNames[d]
		}
		return "每" + strings.Join(names, "、") + " " + clock
	case RepeatMonthly:
		if len(r.Days) == 1 {
			return fmt.Sprintf("每月 %d 号 %s", r.Days[0], clock)
		}
	}
	return clock
}

// RepeatLabel says the kept text of a repeat in words, or "" for none.
func RepeatLabel(text string) string {
	if text == "" {
		return ""
	}
	r, err := ParseRepeat(text, time.Now())
	if err != nil {
		return ""
	}
	return r.Label()
}

// on tells whether the repeat comes back on the day of t.
func (r Repeat) on(t time.Time) bool {
	switch r.Kind {
	case RepeatDaily:
		return true
	case RepeatWeekdays:
		return weekday(t) <= 5
	case RepeatWeekly:
		return slices.Contains(r.Days, weekday(t))
	case RepeatMonthly:
		last := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()
		return len(r.Days) == 1 && t.Day() == min(r.Days[0], last)
	}
	return false
}

// Next returns the first time the repeat comes back strictly after after,
// in after's location; the zero time when it never does.
func (r Repeat) Next(after time.Time) time.Time {
	loc := after.Location()
	y, m, d := after.Date()
	// A year and a little more covers every rule, the 31st of a month
	// included (it falls on each month's last day).
	for i := range 400 {
		day := time.Date(y, m, d+i, 0, 0, 0, 0, loc)
		if !r.on(day) {
			continue
		}
		at := time.Date(day.Year(), day.Month(), day.Day(), r.Hour, r.Minute, 0, 0, loc)
		if at.After(after) {
			return at
		}
	}
	return time.Time{}
}

// repeatFirst is when a recurring item set for at, of rule, first comes
// back: the first time of the rule at or after at, and not before now.
func repeatFirst(rule Repeat, at, now int64) int64 {
	from := max(at, now)
	next := rule.Next(time.UnixMilli(from - 1))
	if next.IsZero() {
		return at
	}
	return next.UnixMilli()
}
