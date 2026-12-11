import { useSyncExternalStore } from "react";

const DAY = 24 * 60 * 60 * 1000;

let clock = Date.now();
const listeners = new Set<() => void>();
let timer = 0;

function subscribe(onTick: () => void) {
  listeners.add(onTick);
  if (!timer) {
    clock = Date.now();
    timer = window.setInterval(() => {
      clock = Date.now();
      for (const l of listeners) l();
    }, 30_000);
  }
  return () => {
    listeners.delete(onTick);
    if (!listeners.size) {
      window.clearInterval(timer);
      timer = 0;
    }
  };
}

/** The time now, which moves on every half minute: for 「5 分钟」 and the like. */
export function useNow(): number {
  return useSyncExternalStore(subscribe, () => clock);
}

const WEEKDAYS = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];

function startOfDay(ms: number): number {
  const d = new Date(ms);
  d.setHours(0, 0, 0, 0);
  return d.getTime();
}

function hhmm(d: Date): string {
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

/** 今天 14:05, 昨天 14:05, 11月5日 14:05, or 2025年11月5日. */
export function formatTime(ms: number, now = Date.now()): string {
  if (!ms) return "";
  const d = new Date(ms);
  const days = Math.round((startOfDay(now) - startOfDay(ms)) / DAY);
  if (days === 0) return `今天 ${hhmm(d)}`;
  if (days === 1) return `昨天 ${hhmm(d)}`;
  if (d.getFullYear() === new Date(now).getFullYear()) return `${d.getMonth() + 1}月${d.getDate()}日 ${hhmm(d)}`;
  return `${d.getFullYear()}年${d.getMonth() + 1}月${d.getDate()}日`;
}

/** The whole time, for tooltips: 2026-11-07 21:45:12. */
export function fullTime(ms: number): string {
  const d = new Date(ms);
  const s = String(d.getSeconds()).padStart(2, "0");
  return `${dayKey(ms)} ${hhmm(d)}:${s}`;
}

/** The day a time falls on, as a key: 2026-11-07, in local time. */
export function dayKey(ms: number): string {
  const d = new Date(ms);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

/** 今天, 昨天, 11月5日 周三, or 2025年11月5日 周三. */
export function dayLabel(ms: number, now = Date.now()): string {
  const d = new Date(ms);
  const days = Math.round((startOfDay(now) - startOfDay(ms)) / DAY);
  if (days === 0) return "今天";
  if (days === 1) return "昨天";
  const date =
    d.getFullYear() === new Date(now).getFullYear()
      ? `${d.getMonth() + 1}月${d.getDate()}日`
      : `${d.getFullYear()}年${d.getMonth() + 1}月${d.getDate()}日`;
  return `${date} ${WEEKDAYS[d.getDay()]}`;
}

/** How long ago a time was: 刚刚, 5 分钟, 2 小时, 3 天. */
export function elapsed(ms: number, now = Date.now()): string {
  if (!ms) return "";
  const m = Math.floor((now - ms) / 60000);
  if (m < 1) return "刚刚";
  if (m < 60) return `${m} 分钟`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} 小时`;
  return `${Math.floor(h / 24)} 天`;
}

/** How long from one time to another: 不到 1 分钟, 5 分钟, 2 小时, 3 天. */
export function duration(from: number, to: number): string {
  const span = elapsed(from, to);
  return span === "刚刚" ? "不到 1 分钟" : span;
}

/** Whether a scheduled item has reached (or passed) its scheduled time. */
export function isItemDue(item: { status: string; scheduledAt: number }, now = Date.now()): boolean {
  return item.status === "scheduled" && item.scheduledAt > 0 && item.scheduledAt <= now;
}

/** Formats a scheduled target time: 今天 18:00, 明天 09:00, 后天 09:00, 12月15日 10:00, or 2027年1月2日 09:00. */
export function formatScheduled(ms: number, now = Date.now()): string {
  if (!ms) return "";
  const d = new Date(ms);
  const diffDays = Math.round((startOfDay(ms) - startOfDay(now)) / DAY);
  if (diffDays === 0) return `今天 ${hhmm(d)}`;
  if (diffDays === 1) return `明天 ${hhmm(d)}`;
  if (diffDays === 2) return `后天 ${hhmm(d)}`;
  if (diffDays === -1) return `昨天 ${hhmm(d)}`;
  if (d.getFullYear() === new Date(now).getFullYear()) return `${d.getMonth() + 1}月${d.getDate()}日 ${hhmm(d)}`;
  return `${d.getFullYear()}年${d.getMonth() + 1}月${d.getDate()}日 ${hhmm(d)}`;
}

/** Short label for a scheduled item in rows and cards, distinguishing upcoming vs due. */
export function scheduledBadge(ms: number, now = Date.now()): { due: boolean; label: string } {
  if (!ms) return { due: false, label: "" };
  const diff = ms - now;
  if (diff <= 0) {
    const ago = elapsed(ms, now);
    return { due: true, label: ago === "刚刚" ? "已到点" : `已到点 · ${ago}前` };
  }
  const mins = Math.ceil(diff / 60_000);
  if (mins < 60) return { due: false, label: `${mins} 分钟后` };
  const hours = Math.floor(mins / 60);
  if (hours < 6) return { due: false, label: `${hours} 小时后` };
  return { due: false, label: formatScheduled(ms, now) };
}

export interface TimePreset {
  label: string;
  hint: string;
  at: number;
}

/** Quick presets for picking a one-shot schedule time. */
export function schedulePresets(now = Date.now()): TimePreset[] {
  const out: TimePreset[] = [];
  const in15 = now + 15 * 60_000;
  out.push({ label: "15 分钟后", hint: hhmm(new Date(in15)), at: in15 });
  const in60 = now + 60 * 60_000;
  out.push({ label: "1 小时后", hint: hhmm(new Date(in60)), at: in60 });

  for (const hour of [18, 20]) {
    const d = new Date(now);
    d.setHours(hour, 0, 0, 0);
    if (d.getTime() > now + 10 * 60_000) {
      const mins = Math.ceil((d.getTime() - now) / 60_000);
      const hint = mins < 60 ? `${mins} 分钟后` : `${Math.round(mins / 60)} 小时后`;
      out.push({ label: `今天 ${hour}:00`, hint, at: d.getTime() });
    }
  }

  const tomorrow = new Date(now);
  tomorrow.setDate(tomorrow.getDate() + 1);
  tomorrow.setHours(9, 0, 0, 0);
  out.push({ label: "明天 09:00", hint: `${tomorrow.getMonth() + 1}月${tomorrow.getDate()}日`, at: tomorrow.getTime() });

  const nextMon = new Date(now);
  const daysToMon = ((8 - nextMon.getDay()) % 7) || 7;
  nextMon.setDate(nextMon.getDate() + daysToMon);
  nextMon.setHours(9, 0, 0, 0);
  if (nextMon.getTime() !== tomorrow.getTime()) {
    out.push({ label: "下周一 09:00", hint: `${nextMon.getMonth() + 1}月${nextMon.getDate()}日`, at: nextMon.getTime() });
  }
  return out;
}

/** Quick snooze options for a due item. */
export function snoozePresets(now = Date.now()): { label: string; at: number }[] {
  const tomorrow = new Date(now);
  tomorrow.setDate(tomorrow.getDate() + 1);
  tomorrow.setHours(9, 0, 0, 0);
  return [
    { label: "15 分钟后", at: now + 15 * 60_000 },
    { label: "1 小时后", at: now + 60 * 60_000 },
    { label: "3 小时后", at: now + 3 * 60 * 60_000 },
    { label: "明天 09:00", at: tomorrow.getTime() },
  ];
}
