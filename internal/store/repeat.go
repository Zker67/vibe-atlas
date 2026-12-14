package store

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// RepeatUnit is what the interval of a repeat counts.
type RepeatUnit string

// The units of repeats.
const (
	RepeatHour  RepeatUnit = "hour"  // 小时
	RepeatDay   RepeatUnit = "day"   // 天
	RepeatWeek  RepeatUnit = "week"  // 周
	RepeatMonth RepeatUnit = "month" // 月
)

// RepeatOff is what clears a repeat where one is given as text.
const RepeatOff = "off"

// maxInterval is the largest interval of each unit.
var maxInterval = map[RepeatUnit]int{RepeatHour: 23, RepeatDay: 99, RepeatWeek: 52, RepeatMonth: 12}

// maxCount is the most rounds a repeat may end after.
const maxCount = 999

// RepeatHelp lists the ways to write a repeat, for errors and descriptions.
const RepeatHelp = "every:2d 每 2 天、every:3h 每 3 小时（every:2h:09:00-18:00 只在这段时间）、every:1d:workdays 工作日、every:2w:1,4 每 2 周的周一和周四（1–7 是周一到周日）、every:1m:15 每月 15 号、every:1m:last 每月最后一天、every:1m:3fri 每月第 3 个周五（lastfri 最后一个周五），可以加 @09:00 指定时间；后面可以跟 until:2027-03-01、count:10、after-done（按完成时间算），用空格隔开。也收 iCalendar RRULE（FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH）和 daily、weekdays、weekly:1,4、monthly:15"

// Repeat is the rule of a recurring item: every Interval Units, from Start,
// with what the unit narrows it to, until it ends. Its text, as kept in
// items.repeat_rule, is a subset of iCalendar's RRULE (RFC 5545) with
// DTSTART in it, such as
// FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900.
// Two rules of its own: BYMONTHDAY=29–31 falls on the last day of shorter
// months (RRULE skips them), X-WINDOW limits an hourly repeat to a time of
// day and X-AFTER=DONE counts the next time from when a round was done.
type Repeat struct {
	Unit     RepeatUnit
	Interval int
	// Start is when the repeat starts, local time, to the minute: the
	// rounds of every N units fall on its phase.
	Start time.Time
	// Hour and Minute are the time of day of a repeat of days, weeks or
	// months.
	Hour, Minute int
	// Workdays keeps a repeat of days to Monday–Friday.
	Workdays bool
	// Weekdays are the days of a repeat of weeks, 1 (Monday) to 7
	// (Sunday), in order.
	Weekdays []int
	// MonthDay is the day of a repeat of months, 1–31, or -1 for the last
	// day; 0 when it falls on the Nth NthDay of the month instead (Nth
	// 1–4, or -1 for the last; NthDay 1–7).
	MonthDay    int
	Nth, NthDay int
	Window      bool
	WindowFrom  int // minutes after midnight
	WindowTo    int
	Until       time.Time // the last day it may come on, local; zero for none
	Count       int       // the rounds it ends after; 0 for none
	AfterDone   bool      // the next round counts from when one was done
}

var dayCodes = []string{"", "MO", "TU", "WE", "TH", "FR", "SA", "SU"}
var dayWords = map[string]int{"mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6, "sun": 7}
var weekdayNames = [...]string{"", "一", "二", "三", "四", "五", "六", "日"}

var (
	everyRe  = regexp.MustCompile(`^every:(\d+)([hdwm])(?::([^@]+))?(?:@(\d{1,2}:\d{2}))?$`)
	legacyRe = regexp.MustCompile(`^(daily|weekdays|weekly|monthly)(:[\d,]*)?(?:@(\d{1,2}:\d{2}))?$`)
	nthRe    = regexp.MustCompile(`^(-1|[1-4]|last)(mon|tue|wed|thu|fri|sat|sun)$`)
	bydayRe  = regexp.MustCompile(`^(-1|[1-4])?(MO|TU|WE|TH|FR|SA|SU)$`)
)

// ParseRepeat reads a repeat from its text: RRULE as kept, the shorthand
// of RepeatHelp or the rules of 0.14.0. The parts left out are taken from
// at (local time): when it starts, the time of day, the weekday of a
// repeat of weeks and the day of a repeat of months.
func ParseRepeat(text string, at time.Time) (Repeat, error) {
	text = strings.TrimSpace(text)
	bad := func(why string) (Repeat, error) {
		if why != "" {
			why = "：" + why
		}
		return Repeat{}, userErr("循环的写法不对%s（%s）", why, RepeatHelp)
	}
	if text == "" {
		return bad("")
	}
	at = at.Local().Truncate(time.Minute)
	r := Repeat{Interval: 1, Start: at, Hour: at.Hour(), Minute: at.Minute()}
	var err error
	if strings.HasPrefix(strings.ToUpper(text), "FREQ=") {
		err = r.parseRRule(text, at)
	} else {
		err = r.parseShort(strings.ToLower(text))
	}
	if err != nil {
		return bad(err.Error())
	}
	if err := r.check(); err != nil {
		return bad(err.Error())
	}
	return r, nil
}

func (r *Repeat) parseShort(text string) error {
	fields := strings.Fields(text)
	rule := fields[0]
	if m := everyRe.FindStringSubmatch(rule); m != nil {
		n, _ := strconv.Atoi(m[1])
		r.Interval = n
		r.Unit = map[string]RepeatUnit{"h": RepeatHour, "d": RepeatDay, "w": RepeatWeek, "m": RepeatMonth}[m[2]]
		if err := r.detail(m[3]); err != nil {
			return err
		}
		if m[4] != "" {
			if err := r.clock(m[4]); err != nil {
				return err
			}
		}
	} else if m := legacyRe.FindStringSubmatch(rule); m != nil {
		switch m[1] {
		case "daily", "weekdays":
			if m[2] != "" {
				return fmt.Errorf("%s 后面不带日子", m[1])
			}
			r.Unit, r.Workdays = RepeatDay, m[1] == "weekdays"
		case "weekly":
			r.Unit = RepeatWeek
		case "monthly":
			r.Unit = RepeatMonth
		}
		if m[2] == ":" {
			return fmt.Errorf("冒号后面少了日子")
		}
		if err := r.detail(strings.TrimPrefix(m[2], ":")); err != nil {
			return err
		}
		if m[3] != "" {
			if err := r.clock(m[3]); err != nil {
				return err
			}
		}
	} else {
		return fmt.Errorf("认不出 %s", rule)
	}
	for _, f := range fields[1:] {
		switch {
		case f == "after-done":
			r.AfterDone = true
		case strings.HasPrefix(f, "until:"):
			d, err := time.ParseInLocation("2006-01-02", strings.TrimPrefix(f, "until:"), time.Local)
			if err != nil {
				return fmt.Errorf("until 要写成 2027-03-01")
			}
			r.Until = d
		case strings.HasPrefix(f, "count:"):
			n, err := strconv.Atoi(strings.TrimPrefix(f, "count:"))
			if err != nil {
				return fmt.Errorf("count 要写成数字")
			}
			r.Count = n
		default:
			return fmt.Errorf("认不出 %s", f)
		}
	}
	return nil
}

// detail reads what narrows a unit in the shorthand: a window of hours,
// workdays, weekdays, or the day of the month.
func (r *Repeat) detail(d string) error {
	d = strings.TrimSpace(d)
	if d == "" {
		return nil
	}
	switch r.Unit {
	case RepeatHour:
		from, to, ok := strings.Cut(d, "-")
		f, ok1 := clockMinutes(from)
		t, ok2 := clockMinutes(to)
		if !ok || !ok1 || !ok2 {
			return fmt.Errorf("时段要写成 09:00-18:00")
		}
		r.Window, r.WindowFrom, r.WindowTo = true, f, t
	case RepeatDay:
		if d != "workdays" {
			return fmt.Errorf("天只能加 workdays")
		}
		r.Workdays = true
	case RepeatWeek:
		for _, f := range strings.Split(d, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil {
				return fmt.Errorf("星期几要写成 1–7")
			}
			r.Weekdays = append(r.Weekdays, n)
		}
	case RepeatMonth:
		if d == "last" {
			r.MonthDay = -1
		} else if m := nthRe.FindStringSubmatch(d); m != nil {
			r.Nth = -1
			if m[1] != "last" && m[1] != "-1" {
				r.Nth, _ = strconv.Atoi(m[1])
			}
			r.NthDay = dayWords[m[2]]
		} else {
			n, err := strconv.Atoi(d)
			if err != nil {
				return fmt.Errorf("每月要写成几号、last 或 3fri")
			}
			r.MonthDay = n
		}
	}
	return nil
}

func (r *Repeat) clock(text string) error {
	m, ok := clockMinutes(text)
	if !ok {
		return fmt.Errorf("时间要写成 09:00")
	}
	r.Hour, r.Minute = m/60, m%60
	if r.Unit == RepeatHour {
		r.Start = time.Date(r.Start.Year(), r.Start.Month(), r.Start.Day(), r.Hour, r.Minute, 0, 0, time.Local)
	}
	return nil
}

func (r *Repeat) parseRRule(text string, at time.Time) error {
	hourSet, minuteSet := false, false
	for _, part := range strings.Split(text, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			return fmt.Errorf("认不出 %s", part)
		}
		k, v = strings.ToUpper(strings.TrimSpace(k)), strings.ToUpper(strings.TrimSpace(v))
		switch k {
		case "FREQ":
			r.Unit = map[string]RepeatUnit{"HOURLY": RepeatHour, "DAILY": RepeatDay, "WEEKLY": RepeatWeek, "MONTHLY": RepeatMonth}[v]
			if r.Unit == "" {
				return fmt.Errorf("FREQ 只能是 HOURLY、DAILY、WEEKLY、MONTHLY")
			}
		case "INTERVAL":
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("INTERVAL 要写成数字")
			}
			r.Interval = n
		case "BYDAY":
			for _, d := range strings.Split(v, ",") {
				m := bydayRe.FindStringSubmatch(d)
				if m == nil {
					return fmt.Errorf("BYDAY 认不出 %s", d)
				}
				day := slices.Index(dayCodes, m[2])
				if m[1] != "" {
					r.Nth, _ = strconv.Atoi(m[1])
					r.NthDay = day
				} else {
					r.Weekdays = append(r.Weekdays, day)
				}
			}
		case "BYMONTHDAY":
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("BYMONTHDAY 要写成数字")
			}
			r.MonthDay = n
		case "BYHOUR":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 23 {
				return fmt.Errorf("BYHOUR 要在 0–23")
			}
			r.Hour, hourSet = n, true
		case "BYMINUTE":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 59 {
				return fmt.Errorf("BYMINUTE 要在 0–59")
			}
			r.Minute, minuteSet = n, true
		case "UNTIL":
			if len(v) < 8 {
				return fmt.Errorf("UNTIL 要写成 20270301")
			}
			d, err := time.ParseInLocation("20060102", v[:8], time.Local)
			if err != nil {
				return fmt.Errorf("UNTIL 要写成 20270301")
			}
			r.Until = d
		case "COUNT":
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("COUNT 要写成数字")
			}
			r.Count = n
		case "DTSTART":
			if len(v) == 15 {
				v = v[:13] // seconds, always 00
			}
			d, err := time.ParseInLocation("20060102T1504", v, time.Local)
			if err != nil {
				return fmt.Errorf("DTSTART 要写成 20261216T0900")
			}
			r.Start = d
		case "X-WINDOW":
			from, to, ok := strings.Cut(v, "-")
			f, ok1 := compactMinutes(from)
			t, ok2 := compactMinutes(to)
			if !ok || !ok1 || !ok2 {
				return fmt.Errorf("X-WINDOW 要写成 0900-1800")
			}
			r.Window, r.WindowFrom, r.WindowTo = true, f, t
		case "X-AFTER":
			if v != "DONE" {
				return fmt.Errorf("X-AFTER 只能是 DONE")
			}
			r.AfterDone = true
		default:
			return fmt.Errorf("不支持 %s", k)
		}
	}
	if r.Unit == "" {
		return fmt.Errorf("缺少 FREQ")
	}
	if r.Unit != RepeatHour {
		if !hourSet {
			r.Hour = r.Start.Hour()
		}
		if !minuteSet {
			r.Minute = r.Start.Minute()
		}
	}
	return nil
}

// check fills in what was left out, from Start, and checks the rule.
func (r *Repeat) check() error {
	if r.Interval < 1 || r.Interval > maxInterval[r.Unit] {
		return fmt.Errorf("每 N %s 的 N 要在 1–%d", unitWord(r.Unit), maxInterval[r.Unit])
	}
	if r.Count < 0 || r.Count > maxCount {
		return fmt.Errorf("次数要在 1–%d", maxCount)
	}
	if r.Window && r.Unit != RepeatHour {
		return fmt.Errorf("时段只用在小时上")
	}
	if r.Workdays && r.Unit != RepeatDay {
		return fmt.Errorf("工作日只用在天上")
	}
	if r.Unit != RepeatWeek && len(r.Weekdays) > 0 && !(r.Unit == RepeatDay && isWorkdays(r.Weekdays)) {
		return fmt.Errorf("星期几只用在周上")
	}
	if r.Unit == RepeatDay && isWorkdays(r.Weekdays) {
		r.Workdays, r.Weekdays = true, nil
	}
	if r.Unit != RepeatMonth && (r.MonthDay != 0 || r.Nth != 0) {
		return fmt.Errorf("几号、第几个周几只用在月上")
	}
	switch r.Unit {
	case RepeatHour:
		r.Hour, r.Minute = r.Start.Hour(), r.Start.Minute()
	case RepeatWeek:
		if len(r.Weekdays) == 0 {
			r.Weekdays = []int{weekday(r.Start)}
		}
		for _, d := range r.Weekdays {
			if d < 1 || d > 7 {
				return fmt.Errorf("星期几要在 1–7")
			}
		}
		slices.Sort(r.Weekdays)
		r.Weekdays = slices.Compact(r.Weekdays)
	case RepeatMonth:
		if r.Nth != 0 {
			if r.MonthDay != 0 || (r.Nth != -1 && (r.Nth < 1 || r.Nth > 4)) || r.NthDay < 1 || r.NthDay > 7 {
				return fmt.Errorf("第几个周几要写成 1–4 或最后一个")
			}
		} else if r.MonthDay == 0 {
			r.MonthDay = r.Start.Day()
		} else if r.MonthDay != -1 && (r.MonthDay < 1 || r.MonthDay > 31) {
			return fmt.Errorf("几号要在 1–31")
		}
	}
	if r.AfterDone {
		// Counted from when a round was done, it keeps the interval only.
		r.Workdays, r.Window = false, false
		r.Weekdays, r.MonthDay, r.Nth, r.NthDay = nil, 0, 0, 0
	}
	return nil
}

func isWorkdays(days []int) bool {
	return slices.Equal(days, []int{1, 2, 3, 4, 5})
}

// clockMinutes reads HH:MM of 24 hours as minutes after midnight.
func clockMinutes(text string) (int, bool) {
	h, m, found := strings.Cut(strings.TrimSpace(text), ":")
	if !found {
		return 0, false
	}
	hour, err1 := strconv.Atoi(h)
	minute, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 || len(m) != 2 {
		return 0, false
	}
	return hour*60 + minute, true
}

// compactMinutes reads HHMM.
func compactMinutes(text string) (int, bool) {
	if len(text) != 4 {
		return 0, false
	}
	return clockMinutes(text[:2] + ":" + text[2:])
}

// weekday is the day of the week of t, 1 (Monday) to 7 (Sunday).
func weekday(t time.Time) int {
	if d := int(t.Weekday()); d != 0 {
		return d
	}
	return 7
}

func unitWord(u RepeatUnit) string {
	return map[RepeatUnit]string{RepeatHour: "小时", RepeatDay: "天", RepeatWeek: "周", RepeatMonth: "个月"}[u]
}

// String is the repeat's text, as kept.
func (r Repeat) String() string {
	parts := []string{"FREQ=" + map[RepeatUnit]string{RepeatHour: "HOURLY", RepeatDay: "DAILY", RepeatWeek: "WEEKLY", RepeatMonth: "MONTHLY"}[r.Unit]}
	if r.Interval > 1 {
		parts = append(parts, fmt.Sprintf("INTERVAL=%d", r.Interval))
	}
	switch {
	case r.Window:
		parts = append(parts, fmt.Sprintf("X-WINDOW=%02d%02d-%02d%02d", r.WindowFrom/60, r.WindowFrom%60, r.WindowTo/60, r.WindowTo%60))
	case r.Workdays:
		parts = append(parts, "BYDAY=MO,TU,WE,TH,FR")
	case len(r.Weekdays) > 0:
		codes := make([]string, len(r.Weekdays))
		for i, d := range r.Weekdays {
			codes[i] = dayCodes[d]
		}
		parts = append(parts, "BYDAY="+strings.Join(codes, ","))
	case r.Nth != 0:
		parts = append(parts, fmt.Sprintf("BYDAY=%d%s", r.Nth, dayCodes[r.NthDay]))
	case r.MonthDay != 0:
		parts = append(parts, fmt.Sprintf("BYMONTHDAY=%d", r.MonthDay))
	}
	if r.Unit != RepeatHour {
		parts = append(parts, fmt.Sprintf("BYHOUR=%d;BYMINUTE=%d", r.Hour, r.Minute))
	}
	if !r.Until.IsZero() {
		parts = append(parts, "UNTIL="+r.Until.Format("20060102"))
	}
	if r.Count > 0 {
		parts = append(parts, fmt.Sprintf("COUNT=%d", r.Count))
	}
	if r.AfterDone {
		parts = append(parts, "X-AFTER=DONE")
	}
	parts = append(parts, "DTSTART="+r.Start.Format("20060102T1504"))
	return strings.Join(parts, ";")
}

// Label says the repeat in words: 每 2 小时，09:00–18:00 之间；工作日
// 09:00；每 2 周的周一、周四 09:00；每月最后一天 20:00；完成后过 3 天
// 09:00; with how it ends: ，共 10 次，到 2027年3月1日.
func (r Repeat) Label() string {
	clock := fmt.Sprintf("%02d:%02d", r.Hour, r.Minute)
	every := func(u string) string {
		if r.Interval == 1 {
			return "每" + u
		}
		return fmt.Sprintf("每 %d %s", r.Interval, u)
	}
	var s string
	switch {
	case r.AfterDone:
		s = fmt.Sprintf("完成后过 %d %s", r.Interval, unitWord(r.Unit))
		if r.Unit != RepeatHour {
			s += " " + clock
		}
	case r.Unit == RepeatHour:
		s = every("小时")
		if r.Window {
			s += fmt.Sprintf("，%02d:%02d–%02d:%02d 之间", r.WindowFrom/60, r.WindowFrom%60, r.WindowTo/60, r.WindowTo%60)
		}
	case r.Unit == RepeatDay:
		switch {
		case r.Workdays && r.Interval == 1:
			s = "工作日 " + clock
		case r.Workdays:
			s = fmt.Sprintf("每 %d 天（只在工作日）%s", r.Interval, clock)
		default:
			s = every("天") + " " + clock
		}
	case r.Unit == RepeatWeek:
		if len(r.Weekdays) == 7 && r.Interval == 1 {
			s = "每天 " + clock
			break
		}
		names := make([]string, len(r.Weekdays))
		for i, d := range r.Weekdays {
			names[i] = "周" + weekdayNames[d]
		}
		if r.Interval == 1 {
			s = "每" + strings.Join(names, "、") + " " + clock
		} else {
			s = fmt.Sprintf("每 %d 周的%s %s", r.Interval, strings.Join(names, "、"), clock)
		}
	case r.Unit == RepeatMonth:
		var which string
		switch {
		case r.Nth == -1:
			which = "最后一个周" + weekdayNames[r.NthDay]
		case r.Nth > 0:
			which = fmt.Sprintf("第 %d 个周%s", r.Nth, weekdayNames[r.NthDay])
		case r.MonthDay == -1:
			which = "最后一天"
		default:
			which = fmt.Sprintf(" %d 号", r.MonthDay)
		}
		if r.Interval == 1 {
			s = "每月" + which + " " + clock
		} else {
			s = fmt.Sprintf("每 %d 个月的%s %s", r.Interval, which, clock)
		}
	}
	if !r.Until.IsZero() {
		s += fmt.Sprintf("，到 %d年%d月%d日", r.Until.Year(), r.Until.Month(), r.Until.Day())
	}
	if r.Count > 0 {
		s += fmt.Sprintf("，共 %d 次", r.Count)
	}
	return s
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

// dayNum counts the days of a date, to step by whole days across changes of
// daylight saving time.
func dayNum(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func (r Repeat) at(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, r.Hour, r.Minute, 0, 0, time.Local)
}

// within tells whether t is not past the last day of the repeat.
func (r Repeat) within(t time.Time) bool {
	if r.Until.IsZero() {
		return true
	}
	y, m, d := r.Until.Date()
	return t.Before(time.Date(y, m, d+1, 0, 0, 0, 0, time.Local))
}

func (r Repeat) inWindow(t time.Time) bool {
	if !r.Window {
		return true
	}
	m := t.Hour()*60 + t.Minute()
	if r.WindowFrom <= r.WindowTo {
		return m >= r.WindowFrom && m <= r.WindowTo
	}
	return m >= r.WindowFrom || m <= r.WindowTo // across midnight
}

// monthDay is the day a repeat of months falls on in month m of year y, or
// 0 when it does not.
func (r Repeat) monthDay(y int, m time.Month) int {
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, time.Local).Day()
	switch {
	case r.Nth > 0:
		first := weekday(time.Date(y, m, 1, 0, 0, 0, 0, time.Local))
		d := 1 + (r.NthDay-first+7)%7 + (r.Nth-1)*7
		if d > last {
			return 0
		}
		return d
	case r.Nth == -1:
		lastWd := weekday(time.Date(y, m, last, 0, 0, 0, 0, time.Local))
		return last - (lastWd-r.NthDay+7)%7
	case r.MonthDay == -1:
		return last
	default:
		return min(r.MonthDay, last)
	}
}

// Next returns the first time the repeat comes back strictly after after,
// on its schedule (AfterDone aside), not before Start nor past Until; the
// zero time when it never does.
func (r Repeat) Next(after time.Time) time.Time {
	after = after.Local()
	found := func(t time.Time) (time.Time, bool) {
		if !r.within(t) {
			return time.Time{}, true
		}
		if t.After(after) && !t.Before(r.Start) {
			return t, true
		}
		return time.Time{}, false
	}
	switch r.Unit {
	case RepeatHour:
		step := time.Duration(r.Interval) * time.Hour
		k := 0
		if after.After(r.Start) {
			k = int(after.Sub(r.Start) / step)
		}
		for i := range 24 * 400 {
			t := r.Start.Add(time.Duration(k+i) * step)
			if !r.within(t) {
				return time.Time{}
			}
			if t.After(after) && r.inWindow(t) {
				return t
			}
		}
	case RepeatDay:
		y, m, d := r.Start.Date()
		k := max(0, (dayNum(after)-dayNum(r.Start))/r.Interval)
		for i := range 1000 {
			t := r.at(y, m, d+(k+i)*r.Interval)
			if r.Workdays && weekday(t) > 5 {
				continue
			}
			if t, done := found(t); done {
				return t
			}
		}
	case RepeatWeek:
		y, m, d := r.Start.Date()
		d -= weekday(r.Start) - 1 // the Monday of its week
		monday := dayNum(time.Date(y, m, d, 0, 0, 0, 0, time.Local))
		k := max(0, (dayNum(after)-monday)/(7*r.Interval))
		for i := range 600 {
			week := d + (k+i)*7*r.Interval
			for _, wd := range r.Weekdays {
				if t, done := found(r.at(y, m, week+wd-1)); done {
					return t
				}
			}
		}
	case RepeatMonth:
		start := r.Start.Year()*12 + int(r.Start.Month()) - 1
		k := max(0, (after.Year()*12+int(after.Month())-1-start)/r.Interval)
		for i := range 600 {
			mi := start + (k+i)*r.Interval
			y, m := mi/12, time.Month(mi%12+1)
			day := r.monthDay(y, m)
			if day == 0 {
				continue
			}
			if t, done := found(r.at(y, m, day)); done {
				return t
			}
		}
	}
	return time.Time{}
}

// NextAfterDone returns when a repeat counted from when a round was done
// comes back after a round done at done; the zero time past Until.
func (r Repeat) NextAfterDone(done time.Time) time.Time {
	done = done.Local()
	var t time.Time
	y, m, d := done.Date()
	switch r.Unit {
	case RepeatHour:
		t = done.Truncate(time.Minute).Add(time.Duration(r.Interval) * time.Hour)
	case RepeatDay:
		t = r.at(y, m, d+r.Interval)
	case RepeatWeek:
		t = r.at(y, m, d+7*r.Interval)
	case RepeatMonth:
		mi := y*12 + int(m) - 1 + r.Interval
		ny, nm := mi/12, time.Month(mi%12+1)
		last := time.Date(ny, nm+1, 0, 0, 0, 0, 0, time.Local).Day()
		t = r.at(ny, nm, min(d, last))
	}
	if !r.within(t) {
		return time.Time{}
	}
	return t
}

// First returns when a recurring item set for at by the repeat is first
// due: the first time of the rule at or after at, and not before now (a
// repeat counted from done is due at at itself, or after the interval from
// now when at is gone); the zero time when it never is.
func (r Repeat) First(at, now time.Time) time.Time {
	if r.AfterDone {
		if !at.Before(now.Add(-time.Minute)) {
			if r.within(at) {
				return at
			}
			return time.Time{}
		}
		return r.NextAfterDone(now)
	}
	from := at
	if now.After(from) {
		from = now
	}
	return r.Next(from.Add(-time.Millisecond))
}

// After returns when the repeat comes back once a round due at due was done
// at done; the zero time when it ends there.
func (r Repeat) After(due, done time.Time) time.Time {
	if r.AfterDone {
		return r.NextAfterDone(done)
	}
	from := done
	if due.After(from) {
		from = due
	}
	return r.Next(from)
}
