/**
 * Recurring items: the rule a scheduled item comes back by, as Go keeps it
 * (internal/store/repeat.go): a subset of iCalendar's RRULE with DTSTART,
 * such as FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900.
 * Go is the source of truth; these read the rule, say it in words, work
 * out the next times for the picker's preview and the queue's at-once view,
 * and write what the picker sets (without DTSTART: Go takes it from the
 * time picked).
 */

export type RepeatUnit = "hour" | "day" | "week" | "month";

export interface RepeatRule {
  unit: RepeatUnit;
  interval: number;
  /** When it starts (Unix ms, to the minute); its rounds fall on its phase. 0 when not given. */
  start: number;
  /** The time of day of a repeat of days, weeks or months. */
  hour: number;
  minute: number;
  /** Days only on Monday–Friday. */
  workdays: boolean;
  /** Weeks: the days, 1 (Monday) to 7 (Sunday), in order. */
  weekdays: number[];
  /** Months: the day, 1–31, or -1 for the last; 0 when it is the nth weekday instead. */
  monthDay: number;
  /** Months: the nth (1–4, or -1 for the last) nthDay (1–7) of the month. */
  nth: number;
  nthDay: number;
  /** Hours: only between these times of day, minutes after midnight. */
  window: { from: number; to: number } | null;
  /** The last day it may come on, YYYY-MM-DD, or "". */
  until: string;
  /** The rounds it ends after, 0 for none. */
  count: number;
  /** The next round counts from when one was done. */
  afterDone: boolean;
}

export const REPEAT_UNITS: { unit: RepeatUnit; label: string }[] = [
  { unit: "hour", label: "小时" },
  { unit: "day", label: "天" },
  { unit: "week", label: "周" },
  { unit: "month", label: "月" },
];

/** The largest interval of each unit. */
export const MAX_INTERVAL: Record<RepeatUnit, number> = { hour: 23, day: 99, week: 52, month: 12 };
export const MAX_COUNT = 999;

export const WEEKDAY_NAMES = ["一", "二", "三", "四", "五", "六", "日"];
const DAY_CODES = ["MO", "TU", "WE", "TH", "FR", "SA", "SU"];
const FREQ: Record<RepeatUnit, string> = { hour: "HOURLY", day: "DAILY", week: "WEEKLY", month: "MONTHLY" };
const UNIT_WORD: Record<RepeatUnit, string> = { hour: "小时", day: "天", week: "周", month: "个月" };

const pad = (n: number) => String(n).padStart(2, "0");
const clock = (minutes: number) => `${pad(Math.floor(minutes / 60))}:${pad(minutes % 60)}`;

/** The weekday of a time, 1 (Monday) to 7 (Sunday). */
export function weekdayOf(ms: number): number {
  const d = new Date(ms).getDay();
  return d === 0 ? 7 : d;
}

/** A rule of every day at 09:00, for the picker to start from. */
export function defaultRule(unit: RepeatUnit = "day"): RepeatRule {
  return {
    unit,
    interval: 1,
    start: 0,
    hour: 9,
    minute: 0,
    workdays: false,
    weekdays: [],
    monthDay: 0,
    nth: 0,
    nthDay: 0,
    window: null,
    until: "",
    count: 0,
    afterDone: false,
  };
}

/** Reads a rule as Go keeps it; null for "" or a rule it cannot read. */
export function parseRepeat(text: string | undefined | null): RepeatRule | null {
  if (!text || !/^FREQ=/i.test(text.trim())) return null;
  const r = defaultRule();
  let freq = "";
  for (const part of text.trim().split(";")) {
    if (!part) continue;
    const eq = part.indexOf("=");
    if (eq < 0) return null;
    const k = part.slice(0, eq).trim().toUpperCase();
    const v = part.slice(eq + 1).trim().toUpperCase();
    switch (k) {
      case "FREQ":
        freq = v;
        break;
      case "INTERVAL":
        r.interval = Number(v);
        break;
      case "BYDAY":
        for (const d of v.split(",")) {
          const m = /^(-1|[1-4])?(MO|TU|WE|TH|FR|SA|SU)$/.exec(d);
          if (!m) return null;
          const day = DAY_CODES.indexOf(m[2]!) + 1;
          if (m[1]) {
            r.nth = Number(m[1]);
            r.nthDay = day;
          } else r.weekdays.push(day);
        }
        break;
      case "BYMONTHDAY":
        r.monthDay = Number(v);
        break;
      case "BYHOUR":
        r.hour = Number(v);
        break;
      case "BYMINUTE":
        r.minute = Number(v);
        break;
      case "UNTIL":
        r.until = `${v.slice(0, 4)}-${v.slice(4, 6)}-${v.slice(6, 8)}`;
        break;
      case "COUNT":
        r.count = Number(v);
        break;
      case "DTSTART": {
        const m = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})/.exec(v);
        if (!m) return null;
        r.start = new Date(+m[1]!, +m[2]! - 1, +m[3]!, +m[4]!, +m[5]!).getTime();
        break;
      }
      case "X-WINDOW": {
        const m = /^(\d{2})(\d{2})-(\d{2})(\d{2})$/.exec(v);
        if (!m) return null;
        r.window = { from: +m[1]! * 60 + +m[2]!, to: +m[3]! * 60 + +m[4]! };
        break;
      }
      case "X-AFTER":
        r.afterDone = v === "DONE";
        break;
      default:
        return null;
    }
  }
  const unit = (Object.keys(FREQ) as RepeatUnit[]).find((u) => FREQ[u] === freq);
  if (!unit || !(r.interval >= 1)) return null;
  r.unit = unit;
  if (unit === "day" && r.weekdays.join() === "1,2,3,4,5") {
    r.workdays = true;
    r.weekdays = [];
  }
  if (unit === "week") r.weekdays.sort((a, b) => a - b);
  if (unit === "hour" && r.start) {
    r.hour = new Date(r.start).getHours();
    r.minute = new Date(r.start).getMinutes();
  }
  return r;
}

/** The rule as Go reads it, without DTSTART: Go takes the start from the time picked. */
export function repeatText(r: RepeatRule): string {
  const parts = [`FREQ=${FREQ[r.unit]}`];
  if (r.interval > 1) parts.push(`INTERVAL=${r.interval}`);
  if (!r.afterDone) {
    if (r.unit === "hour" && r.window) {
      const w = (m: number) => `${pad(Math.floor(m / 60))}${pad(m % 60)}`;
      parts.push(`X-WINDOW=${w(r.window.from)}-${w(r.window.to)}`);
    }
    if (r.unit === "day" && r.workdays) parts.push("BYDAY=MO,TU,WE,TH,FR");
    if (r.unit === "week" && r.weekdays.length) parts.push(`BYDAY=${r.weekdays.map((d) => DAY_CODES[d - 1]).join(",")}`);
    if (r.unit === "month") {
      if (r.nth) parts.push(`BYDAY=${r.nth}${DAY_CODES[r.nthDay - 1]}`);
      else if (r.monthDay) parts.push(`BYMONTHDAY=${r.monthDay}`);
    }
  }
  if (r.unit !== "hour") parts.push(`BYHOUR=${r.hour};BYMINUTE=${r.minute}`);
  if (r.until) parts.push(`UNTIL=${r.until.replaceAll("-", "")}`);
  if (r.count > 0) parts.push(`COUNT=${r.count}`);
  if (r.afterDone) parts.push("X-AFTER=DONE");
  return parts.join(";");
}

/** The rule in words, as Go's Repeat.Label says it. */
export function repeatLabel(rule: RepeatRule | string | undefined | null): string {
  const r = typeof rule === "string" || !rule ? parseRepeat(rule) : rule;
  if (!r) return "";
  const at = clock(r.hour * 60 + r.minute);
  const every = (u: string) => (r.interval === 1 ? `每${u}` : `每 ${r.interval} ${u}`);
  let s = "";
  if (r.afterDone) {
    s = `完成后过 ${r.interval} ${UNIT_WORD[r.unit]}${r.unit === "hour" ? "" : ` ${at}`}`;
  } else if (r.unit === "hour") {
    s = every("小时") + (r.window ? `，${clock(r.window.from)}–${clock(r.window.to)} 之间` : "");
  } else if (r.unit === "day") {
    s = r.workdays ? (r.interval === 1 ? `工作日 ${at}` : `每 ${r.interval} 天（只在工作日）${at}`) : `${every("天")} ${at}`;
  } else if (r.unit === "week") {
    if (r.weekdays.length === 7 && r.interval === 1) s = `每天 ${at}`;
    else {
      const names = r.weekdays.map((d) => `周${WEEKDAY_NAMES[d - 1]}`).join("、");
      s = r.interval === 1 ? `每${names} ${at}` : `每 ${r.interval} 周的${names} ${at}`;
    }
  } else {
    const which =
      r.nth === -1
        ? `最后一个周${WEEKDAY_NAMES[r.nthDay - 1]}`
        : r.nth > 0
          ? `第 ${r.nth} 个周${WEEKDAY_NAMES[r.nthDay - 1]}`
          : r.monthDay === -1
            ? "最后一天"
            : ` ${r.monthDay} 号`;
    s = r.interval === 1 ? `每月${which} ${at}` : `每 ${r.interval} 个月的${which} ${at}`;
  }
  if (r.until) {
    const [y, m, d] = r.until.split("-").map(Number);
    s += `，到 ${y}年${m}月${d}日`;
  }
  if (r.count > 0) s += `，共 ${r.count} 次`;
  return s;
}

/** Whether t (Unix ms) is not past the rule's last day. */
function within(r: RepeatRule, t: number): boolean {
  if (!r.until) return true;
  const [y, m, d] = r.until.split("-").map(Number);
  return t < new Date(y!, m! - 1, d! + 1).getTime();
}

function inWindow(r: RepeatRule, t: number): boolean {
  if (!r.window) return true;
  const d = new Date(t);
  const m = d.getHours() * 60 + d.getMinutes();
  const { from, to } = r.window;
  return from <= to ? m >= from && m <= to : m >= from || m <= to;
}

/** The day a repeat of months falls on in month m (0-based) of year y, or 0 when it does not. */
function monthDayOf(r: RepeatRule, y: number, m: number): number {
  const last = new Date(y, m + 1, 0).getDate();
  if (r.nth > 0) {
    const first = weekdayOf(new Date(y, m, 1).getTime());
    const d = 1 + ((r.nthDay - first + 7) % 7) + (r.nth - 1) * 7;
    return d > last ? 0 : d;
  }
  if (r.nth === -1) return last - ((weekdayOf(new Date(y, m, last).getTime()) - r.nthDay + 7) % 7);
  if (r.monthDay === -1) return last;
  return Math.min(r.monthDay, last);
}

/** Days between two local dates, whole, across changes of daylight saving time. */
function dayDiff(a: Date, b: Date): number {
  return Math.round((Date.UTC(b.getFullYear(), b.getMonth(), b.getDate()) - Date.UTC(a.getFullYear(), a.getMonth(), a.getDate())) / 86_400_000);
}

/**
 * The first time the rule comes back strictly after `after` (Unix ms), on
 * its schedule, not before its start nor past its last day; 0 when never.
 */
export function nextRepeat(r: RepeatRule, after: number): number {
  const start = new Date(r.start || after);
  const at = (y: number, m: number, d: number) => new Date(y, m, d, r.hour, r.minute).getTime();
  /** The time if it is the one: 0 to look on, -1 when past the last day. */
  const take = (t: number) => (!within(r, t) ? -1 : t > after && t >= start.getTime() ? t : 0);
  const a = new Date(after);
  switch (r.unit) {
    case "hour": {
      const step = r.interval * 3_600_000;
      const k = after > start.getTime() ? Math.floor((after - start.getTime()) / step) : 0;
      for (let i = 0; i < 24 * 400; i++) {
        const t = start.getTime() + (k + i) * step;
        if (!within(r, t)) return 0;
        if (t > after && inWindow(r, t)) return t;
      }
      return 0;
    }
    case "day": {
      const k = Math.max(0, Math.floor(dayDiff(start, a) / r.interval));
      for (let i = 0; i < 1000; i++) {
        const t = at(start.getFullYear(), start.getMonth(), start.getDate() + (k + i) * r.interval);
        if (r.workdays && weekdayOf(t) > 5) continue;
        const got = take(t);
        if (got) return Math.max(got, 0);
      }
      return 0;
    }
    case "week": {
      const monday = new Date(start.getFullYear(), start.getMonth(), start.getDate() - (weekdayOf(start.getTime()) - 1));
      const k = Math.max(0, Math.floor(dayDiff(monday, a) / (7 * r.interval)));
      for (let i = 0; i < 600; i++) {
        for (const wd of r.weekdays) {
          const got = take(at(monday.getFullYear(), monday.getMonth(), monday.getDate() + (k + i) * 7 * r.interval + wd - 1));
          if (got) return Math.max(got, 0);
        }
      }
      return 0;
    }
    case "month": {
      const m0 = start.getFullYear() * 12 + start.getMonth();
      const k = Math.max(0, Math.floor((a.getFullYear() * 12 + a.getMonth() - m0) / r.interval));
      for (let i = 0; i < 600; i++) {
        const mi = m0 + (k + i) * r.interval;
        const y = Math.floor(mi / 12);
        const day = monthDayOf(r, y, mi % 12);
        if (!day) continue;
        const got = take(at(y, mi % 12, day));
        if (got) return Math.max(got, 0);
      }
      return 0;
    }
  }
}

/** When a rule counted from done comes back after a round done at `done`; 0 past its last day. */
export function nextAfterDone(r: RepeatRule, done: number): number {
  const d = new Date(done);
  let t: number;
  switch (r.unit) {
    case "hour":
      t = Math.floor(done / 60_000) * 60_000 + r.interval * 3_600_000;
      break;
    case "day":
      t = new Date(d.getFullYear(), d.getMonth(), d.getDate() + r.interval, r.hour, r.minute).getTime();
      break;
    case "week":
      t = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 7 * r.interval, r.hour, r.minute).getTime();
      break;
    case "month": {
      const mi = d.getFullYear() * 12 + d.getMonth() + r.interval;
      const y = Math.floor(mi / 12);
      const last = new Date(y, (mi % 12) + 1, 0).getDate();
      t = new Date(y, mi % 12, Math.min(d.getDate(), last), r.hour, r.minute).getTime();
      break;
    }
  }
  return within(r, t) ? t : 0;
}

/** When the rule comes back once a round due at `due` was done at `done`; 0 when it ends there (its count aside). */
export function repeatAfter(r: RepeatRule, due: number, done: number): number {
  return r.afterDone ? nextAfterDone(r, done) : nextRepeat(r, Math.max(due, done));
}

/** When an item set for `at` by the rule is first due: at or after at, not before now; 0 when never. */
export function firstRepeat(r: RepeatRule, at: number, now: number): number {
  const rule = { ...r, start: r.start || at };
  if (r.afterDone) return at >= now - 60_000 ? (within(rule, at) ? at : 0) : nextAfterDone(rule, now);
  return nextRepeat(rule, Math.max(at, now) - 1);
}

/** The first k times of the rule from `at`, as the picker previews them, its count included. */
export function upcoming(r: RepeatRule, at: number, now: number, k: number): number[] {
  const rule = { ...r, start: r.start || at };
  const out: number[] = [];
  let t = firstRepeat(rule, at, now);
  while (t && out.length < k && (!r.count || out.length < r.count)) {
    out.push(t);
    t = rule.afterDone ? 0 : nextRepeat(rule, t);
  }
  return out;
}
