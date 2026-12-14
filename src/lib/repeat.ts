/**
 * Recurring items: the rule a scheduled item comes back by, as Go keeps it
 * (internal/store/repeat.go): kind[:days]@HH:MM, such as daily@09:00,
 * weekly:1,4@09:00 or monthly:31@20:30. Go is the source of truth; these
 * read the rule, say it in words and work out the next time for the
 * picker's preview and the queue's at-once view.
 */

export type RepeatKind = "daily" | "weekdays" | "weekly" | "monthly";

export interface RepeatRule {
  kind: RepeatKind;
  /** Weekly: the weekdays, 1 (Monday) to 7 (Sunday), in order. Monthly: the one day of the month, 1–31. */
  days: number[];
  hour: number;
  minute: number;
}

export const REPEAT_KINDS: { kind: RepeatKind; label: string }[] = [
  { kind: "daily", label: "每天" },
  { kind: "weekdays", label: "工作日" },
  { kind: "weekly", label: "每周" },
  { kind: "monthly", label: "每月" },
];

export const WEEKDAY_NAMES = ["一", "二", "三", "四", "五", "六", "日"];

const pad = (n: number) => String(n).padStart(2, "0");

/** The weekday of a time, 1 (Monday) to 7 (Sunday). */
export function weekdayOf(ms: number): number {
  const d = new Date(ms).getDay();
  return d === 0 ? 7 : d;
}

/** Reads a rule as kept; null for "" or a rule it cannot read. */
export function parseRepeat(text: string | undefined | null): RepeatRule | null {
  if (!text) return null;
  const m = /^(daily|weekdays|weekly|monthly)(?::([\d,]+))?@(\d{2}):(\d{2})$/.exec(text.trim());
  if (!m) return null;
  const kind = m[1] as RepeatKind;
  const days = m[2] ? m[2].split(",").map(Number) : [];
  const hour = Number(m[3]);
  const minute = Number(m[4]);
  if (hour > 23 || minute > 59) return null;
  if (kind === "weekly" && (days.length === 0 || days.some((d) => d < 1 || d > 7))) return null;
  if (kind === "monthly" && (days.length !== 1 || days[0]! < 1 || days[0]! > 31)) return null;
  if ((kind === "daily" || kind === "weekdays") && days.length > 0) return null;
  const unique = [...new Set(days)];
  unique.sort((a, b) => a - b);
  return { kind, days: unique, hour, minute };
}

/** The rule as Go keeps it. */
export function repeatText(rule: RepeatRule): string {
  const days = rule.kind === "weekly" || rule.kind === "monthly" ? `:${rule.days.join(",")}` : "";
  return `${rule.kind}${days}@${pad(rule.hour)}:${pad(rule.minute)}`;
}

/** The rule in words: 每天 09:00, 工作日 09:00, 每周一、周四 09:00, 每月 15 号 09:00. */
export function repeatLabel(rule: RepeatRule | string | undefined | null): string {
  const r = typeof rule === "string" || !rule ? parseRepeat(rule) : rule;
  if (!r) return "";
  const clock = `${pad(r.hour)}:${pad(r.minute)}`;
  switch (r.kind) {
    case "daily":
      return `每天 ${clock}`;
    case "weekdays":
      return `工作日 ${clock}`;
    case "weekly":
      if (r.days.length === 7) return `每天 ${clock}`;
      return `每${r.days.map((d) => `周${WEEKDAY_NAMES[d - 1]}`).join("、")} ${clock}`;
    case "monthly":
      return `每月 ${r.days[0]} 号 ${clock}`;
  }
}

/** Whether the rule comes back on the day of d. */
function on(rule: RepeatRule, d: Date): boolean {
  switch (rule.kind) {
    case "daily":
      return true;
    case "weekdays":
      return weekdayOf(d.getTime()) <= 5;
    case "weekly":
      return rule.days.includes(weekdayOf(d.getTime()));
    case "monthly": {
      const last = new Date(d.getFullYear(), d.getMonth() + 1, 0).getDate();
      return d.getDate() === Math.min(rule.days[0] ?? 0, last);
    }
  }
}

/** The first time the rule comes back strictly after `after` (Unix ms), local time; 0 when never. */
export function nextRepeat(rule: RepeatRule, after: number): number {
  const start = new Date(after);
  for (let i = 0; i < 400; i++) {
    const day = new Date(start.getFullYear(), start.getMonth(), start.getDate() + i);
    if (!on(rule, day)) continue;
    const at = new Date(day.getFullYear(), day.getMonth(), day.getDate(), rule.hour, rule.minute).getTime();
    if (at > after) return at;
  }
  return 0;
}

/** When an item set for `at` by the rule is first due: the rule's first time at or after at, and not before now. */
export function firstRepeat(rule: RepeatRule, at: number, now: number): number {
  return nextRepeat(rule, Math.max(at, now) - 1) || at;
}
