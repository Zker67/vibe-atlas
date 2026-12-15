import { useState, type KeyboardEvent, type ReactNode } from "react";
import { AlarmClock, BellRing, CalendarClock, CalendarDays, ChevronLeft, ChevronRight, Clock, Minus, Plus, Repeat, X } from "lucide-react";
import { formatScheduled, fullTime, isItemDue, schedulePresets, scheduledBadge, snoozePresets, useNow } from "@/lib/time";
import {
  MAX_COUNT,
  MAX_INTERVAL,
  REPEAT_UNITS,
  WEEKDAY_NAMES,
  defaultRule,
  parseRepeat,
  repeatLabel,
  repeatText,
  upcoming,
  weekdayOf,
  type RepeatRule,
  type RepeatUnit,
} from "@/lib/repeat";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { closeSchedule, useDialogs } from "@/state/dialogs";
import { scheduleItem, scheduleItems, snoozeItem, unscheduleItem } from "@/state/atlas";

const WEEKDAYS = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
const NEAR_DAYS = ["今天", "明天", "后天"];

/** Local midnight of the day a time falls on. */
function midnight(ms: number): number {
  const d = new Date(ms);
  d.setHours(0, 0, 0, 0);
  return d.getTime();
}

/** The midnight `days` days after the given one, safe across daylight-saving changes. */
function addDays(day: number, days: number): number {
  const d = new Date(day);
  d.setDate(d.getDate() + days);
  return d.getTime();
}

/** 今天 12月11日, 明天 12月12日, or 12月15日 周一 (with the year when it is not this one). */
function dayText(day: number, now: number): string {
  const d = new Date(day);
  const sameYear = d.getFullYear() === new Date(now).getFullYear();
  const date = `${sameYear ? "" : `${d.getFullYear()}年`}${d.getMonth() + 1}月${d.getDate()}日`;
  const offset = Math.round((day - midnight(now)) / 86_400_000);
  return offset >= 0 && offset < NEAR_DAYS.length ? `${NEAR_DAYS[offset]} ${date}` : `${date} ${WEEKDAYS[d.getDay()]}`;
}

function pad(n: number): string {
  return String(n).padStart(2, "0");
}

/** Minutes after midnight from 24-hour text: 18:30, 18：30, 18.30, 1830, 930, 9 or 9:5. */
function parseClock(text: string): number | null {
  const t = text.trim().replace(/[：.．。]/g, ":");
  let h: number;
  let m: number;
  const colon = /^(\d{1,2})(?::(\d{1,2}))?$/.exec(t);
  const digits = /^\d{3,4}$/.exec(t);
  if (colon) {
    h = Number(colon[1]);
    m = colon[2] ? Number(colon[2]) : 0;
  } else if (digits) {
    const s = t.padStart(4, "0");
    h = Number(s.slice(0, 2));
    m = Number(s.slice(2));
  } else {
    return null;
  }
  return h <= 23 && m <= 59 ? h * 60 + m : null;
}

function clockText(minutes: number): string {
  return `${pad(Math.floor(minutes / 60))}:${pad(minutes % 60)}`;
}

const CAL_WEEKDAYS = ["一", "二", "三", "四", "五", "六", "日"];

/**
 * A month of days, Monday first, to pick a day from; days before today are greyed out.
 * It takes the place of the presets at the same height, so the popover never resizes and flips.
 */
function MiniCalendar({ value, now, onPick }: { value: number; now: number; onPick(day: number): void }) {
  const [month, setMonth] = useState(() => {
    const d = new Date(value);
    return new Date(d.getFullYear(), d.getMonth(), 1).getTime();
  });
  const today = midnight(now);
  const first = new Date(month);
  const lead = (first.getDay() + 6) % 7;
  const start = addDays(month, -lead);
  const days = Array.from({ length: 42 }, (_, i) => addDays(start, i));
  const thisMonth = new Date(today).getFullYear() * 12 + new Date(today).getMonth();
  const shown = first.getFullYear() * 12 + first.getMonth();

  function shift(by: number) {
    setMonth((m) => {
      const d = new Date(m);
      return new Date(d.getFullYear(), d.getMonth() + by, 1).getTime();
    });
  }

  return (
    <div className="flex h-full flex-col gap-1">
      <div className="flex h-6 items-center justify-between">
        <button
          type="button"
          aria-label="上个月"
          disabled={shown <= thisMonth}
          onClick={() => shift(-1)}
          className="grid size-6 place-items-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-30"
        >
          <ChevronLeft className="size-3.5" />
        </button>
        <span className="text-xs font-medium tabular-nums">
          {first.getFullYear()}年{first.getMonth() + 1}月
        </span>
        <button
          type="button"
          aria-label="下个月"
          onClick={() => shift(1)}
          className="grid size-6 place-items-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          <ChevronRight className="size-3.5" />
        </button>
      </div>
      <div className="grid grid-cols-7 text-center text-[11px] text-muted-foreground">
        {CAL_WEEKDAYS.map((w) => (
          <span key={w} className="h-5 leading-5">
            {w}
          </span>
        ))}
      </div>
      <div role="grid" aria-label="选择日期" className="grid grid-cols-7 gap-y-px">
        {days.map((d) => {
          const date = new Date(d);
          const past = d < today;
          const outside = date.getMonth() !== first.getMonth();
          const selected = d === value;
          return (
            <button
              key={d}
              type="button"
              disabled={past}
              aria-pressed={selected}
              aria-label={`${date.getMonth() + 1}月${date.getDate()}日`}
              onClick={() => onPick(d)}
              className={cn(
                "mx-auto grid h-6 w-8 place-items-center rounded-md text-xs tabular-nums transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none disabled:pointer-events-none disabled:opacity-30",
                outside && "text-muted-foreground/60",
                d === today && !selected && "font-semibold text-scheduled",
                selected && "bg-primary font-medium text-primary-foreground hover:bg-primary hover:text-primary-foreground",
              )}
            >
              {date.getDate()}
            </button>
          );
        })}
      </div>
    </div>
  );
}

/** The grey track the repeat options' controls sit in, and the buttons in it, pressed or not. */
const TRACK_CLASS = "rounded-md bg-muted p-0.5";
const TRACK_BUTTON_CLASS =
  "h-6 truncate rounded-[5px] px-1 text-xs text-muted-foreground transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none";
const TRACK_ON_CLASS = "bg-background font-medium text-foreground shadow-xs dark:bg-foreground/15";

/** A row of buttons, one of them pressed, as the segmented controls of the repeat options. */
function Segments<T extends string | number>({
  label,
  options,
  value,
  onChange,
  disabled = false,
}: {
  label: string;
  options: { value: T; label: string; title?: string }[];
  value: T;
  onChange(value: T): void;
  disabled?: boolean;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className={cn("grid min-w-0 flex-1 gap-0.5", TRACK_CLASS, disabled && "pointer-events-none opacity-40")}
      style={{ gridTemplateColumns: `repeat(${options.length}, minmax(0, 1fr))` }}
    >
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          aria-pressed={value === o.value}
          disabled={disabled}
          title={o.title}
          onClick={() => onChange(o.value)}
          className={cn(TRACK_BUTTON_CLASS, value === o.value && TRACK_ON_CLASS)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

/** A whole number to type or step with − and ＋, kept between min and max. */
function Stepper({ label, value, min, max, onChange }: { label: string; value: number; min: number; max: number; onChange(value: number): void }) {
  const [draft, setDraft] = useState<string | null>(null);
  const step = (by: number) => {
    setDraft(null);
    onChange(Math.min(max, Math.max(min, value + by)));
  };
  return (
    <div className={cn("flex h-7 shrink-0 items-center gap-0.5", TRACK_CLASS)}>
      <button
        type="button"
        aria-label="减一"
        disabled={value <= min}
        onClick={() => step(-1)}
        className="grid size-6 place-items-center rounded-[5px] text-muted-foreground hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-30"
      >
        <Minus className="size-3" />
      </button>
      <input
        type="text"
        inputMode="numeric"
        aria-label={label}
        value={draft ?? String(value)}
        onChange={(e) => {
          setDraft(e.target.value);
          const n = Number(e.target.value.trim());
          if (Number.isInteger(n) && n >= min && n <= max) onChange(n);
        }}
        onKeyDown={(e) => {
          if (e.key === "ArrowUp" || e.key === "ArrowDown") {
            e.preventDefault();
            step(e.key === "ArrowUp" ? 1 : -1);
          }
        }}
        onFocus={(e) => e.currentTarget.select()}
        onBlur={() => setDraft(null)}
        className={cn("meta-mono h-6 w-9 rounded-[5px] text-center text-xs focus-visible:outline-none", TRACK_ON_CLASS)}
      />
      <button
        type="button"
        aria-label="加一"
        disabled={value >= max}
        onClick={() => step(1)}
        className="grid size-6 place-items-center rounded-[5px] text-muted-foreground hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-30"
      >
        <Plus className="size-3" />
      </button>
    </div>
  );
}

/** A 24-hour time of day to type, as the hours' window takes it. */
function ClockField({ label, value, onChange, disabled }: { label: string; value: string; onChange(text: string): void; disabled: boolean }) {
  const minutes = parseClock(value);
  return (
    <input
      type="text"
      inputMode="numeric"
      aria-label={label}
      aria-invalid={!disabled && minutes === null}
      disabled={disabled}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      onFocus={(e) => e.currentTarget.select()}
      onBlur={() => {
        if (minutes !== null) onChange(clockText(minutes));
      }}
      className="meta-mono h-7 w-16 rounded-md bg-muted px-1 text-center text-xs transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none disabled:opacity-40 aria-invalid:ring-1 aria-invalid:ring-destructive"
    />
  );
}

/** The label column of the repeat options. */
const LABEL_CLASS = "text-xs font-medium text-muted-foreground";
const WINDOW_OPTIONS: { value: "all" | "window"; label: string }[] = [
  { value: "all", label: "全天" },
  { value: "window", label: "指定时段" },
];
const WORKDAY_OPTIONS: { value: "all" | "workdays"; label: string; title?: string }[] = [
  { value: "all", label: "不限" },
  { value: "workdays", label: "只在工作日", title: "周一到周五" },
];
const UNIT_OPTIONS = REPEAT_UNITS.map((u) => ({ value: u.unit, label: u.label }));
type MonthMode = "date" | "last" | "nth";
type EndMode = "never" | "until" | "count";
const END_OPTIONS: { value: EndMode; label: string }[] = [
  { value: "never", label: "永不" },
  { value: "until", label: "到某天" },
  { value: "count", label: "共几次" },
];
const AFTER_OPTIONS: { value: "schedule" | "done"; label: string }[] = [
  { value: "schedule", label: "按日程" },
  { value: "done", label: "按完成时间" },
];
const NTH_OPTIONS = [
  { value: 1, label: "第 1 个" },
  { value: 2, label: "第 2 个" },
  { value: 3, label: "第 3 个" },
  { value: 4, label: "第 4 个" },
  { value: -1, label: "最后一个" },
];
const SELECT_CLASS =
  "h-7 min-w-0 flex-1 rounded-md bg-muted px-1.5 text-xs transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none dark:[color-scheme:dark]";

/** YYYY-MM-DD of a local day. */
function isoDay(day: number): string {
  const d = new Date(day);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** Local midnight of a YYYY-MM-DD day. */
function fromIsoDay(text: string): number {
  const [y, m, d] = text.split("-").map(Number);
  return new Date(y!, m! - 1, d!).getTime();
}

/** The repeat being set in the picker, everything it can say, whichever unit is shown. */
interface RepeatDraft {
  interval: number;
  unit: RepeatUnit;
  windowOn: boolean;
  from: string;
  to: string;
  workdays: boolean;
  weekdays: number[];
  monthMode: MonthMode;
  nth: number;
  nthDay: number;
  end: EndMode;
  /** Local midnight of the last day. */
  until: number;
  count: number;
  afterDone: boolean;
}

/** The draft for a rule set before, or for a new one starting on day. */
function repeatDraft(current: RepeatRule | null, day: number): RepeatDraft {
  const date = new Date(day).getDate();
  const nth = Math.ceil(date / 7);
  const r = current ?? defaultRule("day");
  const window = r.window ?? { from: 9 * 60, to: 18 * 60 };
  return {
    interval: r.interval,
    unit: r.unit,
    windowOn: !!r.window,
    from: clockText(window.from),
    to: clockText(window.to),
    workdays: r.workdays,
    weekdays: r.weekdays.length ? r.weekdays : [weekdayOf(day)],
    monthMode: r.nth ? "nth" : r.monthDay === -1 ? "last" : "date",
    nth: r.nth || (nth > 4 ? -1 : nth),
    nthDay: r.nthDay || weekdayOf(day),
    end: r.count ? "count" : r.until ? "until" : "never",
    until: r.until ? fromIsoDay(r.until) : new Date(new Date(day).getFullYear(), new Date(day).getMonth() + 3, date).getTime(),
    count: r.count || 10,
    afterDone: r.afterDone,
  };
}

/**
 * The repeat options, in the place of the presets: every how many of which
 * unit, what each unit takes, when it ends, whether it counts from when a
 * round was done, and the rule in words with its next times.
 */
function RepeatOptions({
  draft,
  onDraft,
  monthDay,
  onUntilCalendar,
  now,
  preview,
}: {
  draft: RepeatDraft;
  onDraft(patch: Partial<RepeatDraft>): void;
  /** The day of the month the start day falls on, for 几号. */
  monthDay: number;
  onUntilCalendar(): void;
  now: number;
  preview: { label: string; next: string; error: boolean };
}) {
  const off = draft.afterDone;
  const { unit } = draft;
  return (
    <div className="flex h-full flex-col gap-2 px-1">
      {/* Labels in one column, controls in the other, one gap between every row; what a choice adds sits under it. */}
      <div className="grid grid-cols-[1.75rem_minmax(0,1fr)] items-center gap-x-2 gap-y-2">
        <span className={LABEL_CLASS}>每</span>
        <div className="flex min-w-0 items-center gap-1.5">
          <Stepper label="间隔" value={draft.interval} min={1} max={MAX_INTERVAL[unit]} onChange={(interval) => onDraft({ interval })} />
          <Segments
            label="单位"
            options={UNIT_OPTIONS}
            value={unit}
            onChange={(u) => onDraft({ unit: u, interval: Math.min(draft.interval, MAX_INTERVAL[u]) })}
          />
        </div>
        {unit === "hour" && (
          <>
            <span className={LABEL_CLASS}>时段</span>
            <Segments
              label="时段"
              disabled={off}
              options={WINDOW_OPTIONS}
              value={draft.windowOn ? "window" : "all"}
              onChange={(v) => onDraft({ windowOn: v === "window" })}
            />
            {draft.windowOn && (
              <div className={cn("col-start-2 flex items-center gap-1.5", off && "pointer-events-none opacity-40")}>
                <ClockField label="从几点" value={draft.from} disabled={off} onChange={(from) => onDraft({ from })} />
                <span className="text-xs text-muted-foreground">到</span>
                <ClockField label="到几点" value={draft.to} disabled={off} onChange={(to) => onDraft({ to })} />
                <span className="ml-auto text-[11px] text-muted-foreground">段外的跳过</span>
              </div>
            )}
          </>
        )}
        {unit === "day" && (
          <>
            <span className={LABEL_CLASS}>哪天</span>
            <Segments
              label="哪天"
              disabled={off}
              options={WORKDAY_OPTIONS}
              value={draft.workdays ? "workdays" : "all"}
              onChange={(v) => onDraft({ workdays: v === "workdays" })}
            />
          </>
        )}
        {unit === "week" && (
          <>
            <span className={LABEL_CLASS}>周几</span>
            <div role="group" aria-label="星期几" className={cn("grid grid-cols-7 gap-0.5", TRACK_CLASS, off && "pointer-events-none opacity-40")}>
              {WEEKDAY_NAMES.map((name, i) => {
                const d = i + 1;
                const on = draft.weekdays.includes(d);
                return (
                  <button
                    key={d}
                    type="button"
                    aria-pressed={on}
                    aria-label={`周${name}`}
                    disabled={off}
                    onClick={() => {
                      const days = on ? draft.weekdays.filter((x) => x !== d) : [...draft.weekdays, d];
                      days.sort((a, b) => a - b);
                      onDraft({ weekdays: days });
                    }}
                    className={cn(TRACK_BUTTON_CLASS, on && TRACK_ON_CLASS)}
                  >
                    {name}
                  </button>
                );
              })}
            </div>
          </>
        )}
        {unit === "month" && (
          <>
            <span className={LABEL_CLASS}>哪天</span>
            <Segments
              label="每月哪天"
              disabled={off}
              options={[
                { value: "date" as MonthMode, label: `${monthDay} 号`, title: "改下面的开始日期换一天" },
                { value: "last" as MonthMode, label: "最后一天" },
                { value: "nth" as MonthMode, label: "第几个周几" },
              ]}
              value={draft.monthMode}
              onChange={(monthMode) => onDraft({ monthMode })}
            />
            {draft.monthMode === "nth" && (
              <div className={cn("col-start-2 flex items-center gap-1.5", off && "pointer-events-none opacity-40")}>
                <select
                  aria-label="第几个"
                  className={SELECT_CLASS}
                  disabled={off}
                  value={draft.nth}
                  onChange={(e) => onDraft({ nth: Number(e.target.value) })}
                >
                  {NTH_OPTIONS.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
                <select
                  aria-label="周几"
                  className={SELECT_CLASS}
                  disabled={off}
                  value={draft.nthDay}
                  onChange={(e) => onDraft({ nthDay: Number(e.target.value) })}
                >
                  {WEEKDAY_NAMES.map((name, i) => (
                    <option key={name} value={i + 1}>
                      周{name}
                    </option>
                  ))}
                </select>
              </div>
            )}
            {draft.monthMode === "date" && monthDay > 28 && (
              <p className={cn("col-start-2 text-[11px] text-muted-foreground", off && "opacity-40")}>没有 {monthDay} 号的月份用月末</p>
            )}
          </>
        )}
        <span className={LABEL_CLASS}>结束</span>
        <Segments label="结束" options={END_OPTIONS} value={draft.end} onChange={(end) => onDraft({ end })} />
        {draft.end !== "never" && (
          <div className="col-start-2 flex items-center gap-1.5">
            {draft.end === "until" && (
              <button
                type="button"
                onClick={onUntilCalendar}
                className="inline-flex h-7 items-center gap-1.5 rounded-md bg-muted px-2 text-xs tabular-nums transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
              >
                <CalendarDays className="size-3.5 text-muted-foreground" />
                {dayText(draft.until, now)}
                <span className="text-muted-foreground">为止</span>
              </button>
            )}
            {draft.end === "count" && (
              <>
                <Stepper label="次数" value={draft.count} min={1} max={MAX_COUNT} onChange={(count) => onDraft({ count })} />
                <span className="text-[11px] text-muted-foreground">次后结束</span>
              </>
            )}
          </div>
        )}
        <span className={LABEL_CLASS}>算法</span>
        <Segments
          label="从哪里算"
          options={AFTER_OPTIONS}
          value={draft.afterDone ? "done" : "schedule"}
          onChange={(v) => onDraft({ afterDone: v === "done" })}
        />
      </div>
      <div className="rounded-md bg-muted/60 px-2 py-1.5 text-xs">
        <div className={cn("font-medium", preview.error && "text-destructive")}>{preview.label}</div>
        {preview.next && <div className="text-[11px] text-muted-foreground">{preview.next}</div>}
      </div>
    </div>
  );
}

/**
 * Shared body for picking a schedule: quick presets and a 24-hour custom
 * time for once, or, with 循环 on, a repeat in the presets' place.
 */
function SchedulePickerBody({
  currentAt,
  currentRepeat = "",
  onPick,
  onClear,
}: {
  currentAt: number;
  /** The rule of a recurring item, "" for none. */
  currentRepeat?: string;
  /** The time picked, and the rule as Go keeps it, "" for once. */
  onPick(at: number, repeat: string): void;
  onClear?: () => void;
}) {
  const now = useNow();
  const current = parseRepeat(currentRepeat);
  const base = currentAt > now ? currentAt : now + 60 * 60_000;
  const [day, setDay] = useState(() => midnight(base));
  const [clock, setClock] = useState(() => {
    if (current && current.unit !== "hour") return clockText(current.hour * 60 + current.minute);
    const d = new Date(base);
    return clockText(d.getHours() * 60 + d.getMinutes());
  });
  const [calendar, setCalendar] = useState<"start" | "until" | null>(null);
  const [loop, setLoop] = useState(!!current);
  const [draft, setDraft] = useState(() => repeatDraft(current, midnight(base)));
  const [monthDay, setMonthDay] = useState(() =>
    current?.unit === "month" && current.monthDay > 0 ? current.monthDay : new Date(base).getDate(),
  );
  const presets = schedulePresets(now);
  const onDraft = (patch: Partial<RepeatDraft>) => setDraft((d) => ({ ...d, ...patch }));

  /** Picks a day; a repeat on a day of the month follows it. */
  function pickDay(d: number) {
    setDay(d);
    setMonthDay(new Date(d).getDate());
  }

  const today = midnight(now);
  const minutes = parseClock(clock);
  const at = minutes === null ? 0 : new Date(day).setHours(Math.floor(minutes / 60), minutes % 60, 0, 0);
  const past = at > 0 && at <= now;

  const windowFrom = parseClock(draft.from);
  const windowTo = parseClock(draft.to);
  const { unit, afterDone } = draft;
  const noWeekdays = loop && unit === "week" && !afterDone && draft.weekdays.length === 0;
  const badWindow = loop && unit === "hour" && !afterDone && draft.windowOn && (windowFrom === null || windowTo === null);
  const rule: RepeatRule | null =
    loop && minutes !== null && !noWeekdays && !badWindow
      ? {
          ...defaultRule(unit),
          interval: draft.interval,
          hour: Math.floor(minutes / 60),
          minute: minutes % 60,
          workdays: unit === "day" && draft.workdays,
          weekdays: unit === "week" ? draft.weekdays : [],
          monthDay: unit === "month" && draft.monthMode !== "nth" ? (draft.monthMode === "last" ? -1 : monthDay) : 0,
          nth: unit === "month" && draft.monthMode === "nth" ? draft.nth : 0,
          nthDay: unit === "month" && draft.monthMode === "nth" ? draft.nthDay : 0,
          window: unit === "hour" && draft.windowOn ? { from: windowFrom!, to: windowTo! } : null,
          until: draft.end === "until" ? isoDay(draft.until) : "",
          count: draft.end === "count" ? draft.count : 0,
          afterDone,
        }
      : null;
  // Go starts the repeat from the time picked, at its first time on or after it, today's gone by or not.
  const times = rule && at > 0 ? upcoming(rule, at, now, 3) : [];
  const ok = loop ? times.length > 0 : at > 0 && !past;
  const pick = () => {
    if (!ok) return;
    if (!rule) return onPick(at, "");
    // Set again as it was, it keeps its start, and with it the rounds its count has had.
    const text = repeatText(rule);
    onPick(at, current && at === currentAt && repeatText(current) === text ? currentRepeat : text);
  };

  /** 12月18日, with the time when it repeats by hours, only the time on the day of the first. */
  function shortTime(t: number): string {
    const d = new Date(t);
    const hm = clockText(d.getHours() * 60 + d.getMinutes());
    if (unit !== "hour") return `${d.getMonth() + 1}月${d.getDate()}日`;
    return midnight(t) === midnight(times[0]!) ? hm : `${d.getMonth() + 1}月${d.getDate()}日 ${hm}`;
  }

  const preview = noWeekdays
    ? { label: "至少选一天", next: "", error: true }
    : badWindow
      ? { label: "时间段格式如 09:00", next: "", error: true }
      : !rule
        ? { label: "还没选好", next: "", error: false }
        : {
            label: repeatLabel(rule),
            next: !times.length
              ? "按这个结束条件，不会再提醒"
              : afterDone
                ? `第一次 ${formatScheduled(times[0]!, now)}，之后从每次完成时算`
                : `下次 ${formatScheduled(times[0]!, now)}${times.length > 1 ? `，之后 ${times.slice(1).map(shortTime).join("、")}` : ""}`,
            error: !times.length,
          };

  /** ↑ ↓ move the time by 5 minutes, wrapping within the day. */
  function onClockKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.preventDefault();
    const cur = minutes ?? 0;
    const step = e.key === "ArrowUp" ? 5 : -5;
    const next = (Math.round(cur / 5) * 5 + step + 1440) % 1440;
    setClock(clockText(next));
  }

  return (
    <div className="flex flex-col gap-2">
      {/* The presets and their calendar share one height, so it never resizes; the repeat options take as much as they need. */}
      <div className={loop ? undefined : "h-52"}>
        {calendar === "start" ? (
          <MiniCalendar
            value={day}
            now={now}
            onPick={(d) => {
              pickDay(d);
              setCalendar(null);
            }}
          />
        ) : calendar === "until" ? (
          <div className="flex h-full flex-col gap-1.5">
            <div className="flex items-center justify-between px-1">
              <span className="text-xs font-medium">到哪天为止（含这一天）</span>
              <button
                type="button"
                onClick={() => setCalendar(null)}
                className="-my-1 inline-flex h-6 items-center rounded-md px-1.5 text-xs text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                返回
              </button>
            </div>
            <MiniCalendar
              value={draft.until}
              now={now}
              onPick={(d) => {
                onDraft({ until: d });
                setCalendar(null);
              }}
            />
          </div>
        ) : loop ? (
          <RepeatOptions
            draft={draft}
            onDraft={onDraft}
            monthDay={monthDay}
            onUntilCalendar={() => setCalendar("until")}
            now={now}
            preview={preview}
          />
        ) : (
          <div className="flex flex-col gap-0.5">
            {presets.map((p) => (
              <button
                key={p.label}
                type="button"
                onClick={() => onPick(p.at, "")}
                className="flex h-8 items-center justify-between rounded-md px-2 text-xs transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
              >
                <span className="flex items-center gap-2 font-medium">
                  <Clock className="size-3.5 text-scheduled" />
                  {p.label}
                </span>
                <span className="meta-mono text-muted-foreground">{p.hint}</span>
              </button>
            ))}
          </div>
        )}
      </div>
      <div className="h-px bg-border" />
      <form
        className="flex flex-col gap-2 px-1"
        onSubmit={(e) => {
          e.preventDefault();
          pick();
        }}
      >
        <div className="flex items-center justify-between">
          <span className="text-xs font-medium text-muted-foreground">
            {!loop ? "自定义时间" : unit === "hour" ? "从哪天开始、第一次几点" : "从哪天开始、几点提醒"}
          </span>
          <button
            type="button"
            aria-pressed={loop}
            title={loop ? "改回只提醒一次" : "按小时、天、周或月重复提醒，可以设结束条件"}
            onClick={() => {
              setCalendar(null);
              if (!loop && !current) onDraft({ weekdays: [weekdayOf(day)] });
              setLoop(!loop);
            }}
            className={cn(
              "-my-1 inline-flex h-6 items-center gap-1 rounded-md px-1.5 text-xs text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none",
              loop && "signal-chip [--chip:var(--scheduled)] font-medium",
            )}
          >
            <Repeat className="size-3.5" />
            循环
          </button>
        </div>
        <div className="flex items-center gap-1.5">
          <div className="flex h-7 min-w-0 flex-1 items-center rounded-md border border-input">
            <button
              type="button"
              aria-label="前一天"
              disabled={day <= today}
              onClick={() => pickDay(addDays(day, -1))}
              className="grid h-full w-6 shrink-0 place-items-center rounded-l-md text-muted-foreground hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-30"
            >
              <ChevronLeft className="size-3.5" />
            </button>
            <button
              type="button"
              onClick={() => setCalendar((c) => (c === "start" ? null : "start"))}
              className="h-full min-w-0 flex-1 truncate text-center text-xs tabular-nums hover:bg-accent/60"
            >
              {dayText(day, now)}
            </button>
            <button
              type="button"
              aria-label="后一天"
              onClick={() => pickDay(addDays(day, 1))}
              className="grid h-full w-6 shrink-0 place-items-center text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <ChevronRight className="size-3.5" />
            </button>
            <button
              type="button"
              aria-label="选择日期"
              aria-expanded={calendar === "start"}
              title="选择日期"
              onClick={() => setCalendar((c) => (c === "start" ? null : "start"))}
              className={cn(
                "grid h-full w-6 shrink-0 place-items-center rounded-r-md border-l border-input text-muted-foreground hover:bg-accent hover:text-foreground",
                calendar === "start" && "bg-accent text-foreground",
              )}
            >
              <CalendarDays className="size-3.5" />
            </button>
          </div>
          <input
            type="text"
            inputMode="numeric"
            aria-label="时间（24 小时制）"
            aria-invalid={minutes === null}
            placeholder="18:30"
            value={clock}
            onChange={(e) => setClock(e.target.value)}
            onKeyDown={onClockKey}
            onFocus={(e) => e.currentTarget.select()}
            onBlur={() => {
              if (minutes !== null) setClock(clockText(minutes));
            }}
            className="meta-mono h-7 w-16 shrink-0 rounded-md border border-input bg-transparent px-2 text-center text-xs focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none aria-invalid:border-destructive"
          />
        </div>
        <div className="flex items-center justify-end gap-1.5">
          {currentAt > 0 && onClear && (
            <Button type="button" variant="ghost" size="sm" className="mr-auto h-7 px-2 text-xs text-muted-foreground" onClick={onClear}>
              <X className="size-3.5" />
              取消定时
            </Button>
          )}
          <span className={cn("text-[11px]", (!loop && past) || minutes === null ? "text-destructive" : "text-muted-foreground")}>
            {minutes === null
              ? "时间格式如 18:30"
              : loop
                ? times[0]
                  ? scheduledBadge(times[0], now).label
                  : ""
                : past
                  ? "这个时间已过"
                  : scheduledBadge(at, now).label}
          </span>
          <Button type="submit" size="sm" className="h-7 px-3 text-xs" disabled={!ok}>
            确定
          </Button>
        </div>
      </form>
    </div>
  );
}

/** Inline popover for setting or changing an item's schedule from the detail panel. */
export function SchedulePopover({
  value,
  repeat = "",
  onPick,
  onClear,
  align = "start",
  children,
}: {
  value: number;
  /** The rule of a recurring item, "" for none. */
  repeat?: string;
  /** The time picked, and the rule as Go keeps it, "" for once. */
  onPick(at: number, repeat: string): void;
  onClear?: () => void;
  align?: "start" | "center" | "end";
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{children}</PopoverTrigger>
      <PopoverContent align={align} className="w-80 p-2.5">
        <SchedulePickerBody
          key={`${value}-${repeat}`}
          currentAt={value}
          currentRepeat={repeat}
          onPick={(at, rule) => {
            setOpen(false);
            onPick(at, rule);
          }}
          onClear={
            onClear
              ? () => {
                  setOpen(false);
                  onClear();
                }
              : undefined
          }
        />
      </PopoverContent>
    </Popover>
  );
}

/** Global dialog opened when scheduling from context menus, multi-select, or status pickers. */
export function ScheduleDialog() {
  const req = useDialogs((s) => s.schedule);
  const open = !!req;
  const count = req?.ids.length ?? 0;

  return (
    <Dialog open={open} onOpenChange={(o) => !o && closeSchedule()}>
      <DialogContent className="w-[22rem] gap-3 p-4">
        <DialogHeader className="gap-1">
          <DialogTitle className="flex items-center gap-2 text-sm">
            <CalendarClock className="size-4 text-scheduled" />
            {req?.title ?? (count > 1 ? `为 ${count} 条改进点设置定时` : req?.currentAt ? "修改定时" : "设置定时")}
          </DialogTitle>
          <DialogDescription className="text-xs">
            到时间会弹出桌面通知并高亮提醒，不会自动切换为「进行中」。点「循环」可以按小时、天、周或月重复提醒，还能设结束条件。
          </DialogDescription>
        </DialogHeader>
        {req && (
          <SchedulePickerBody
            key={`${req.ids.join(",")}-${req.currentAt ?? 0}-${req.currentRepeat ?? ""}`}
            currentAt={req.currentAt ?? 0}
            currentRepeat={req.currentRepeat}
            onPick={(at, repeat) => {
              const ids = req.ids;
              closeSchedule();
              if (ids.length === 1) void scheduleItem(ids[0]!, at, repeat);
              else if (ids.length > 1) void scheduleItems(ids, at, repeat);
            }}
            onClear={
              req.ids.length === 1 && (req.currentAt ?? 0) > 0
                ? () => {
                    const id = req.ids[0]!;
                    closeSchedule();
                    void unscheduleItem(id);
                  }
                : undefined
            }
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

/** Compact scheduled/due chip shown in queue rows and cross-project lists. */
export function ScheduledChip({
  item,
  now,
  className,
}: {
  item: { status: string; scheduledAt: number; repeat?: string };
  now: number;
  className?: string;
}) {
  if (item.status !== "scheduled" || !item.scheduledAt) return null;
  const { due, label } = scheduledBadge(item.scheduledAt, now);
  const rule = repeatLabel(item.repeat);
  return (
    <span
      title={rule ? `${fullTime(item.scheduledAt)} · 循环：${rule}` : fullTime(item.scheduledAt)}
      className={cn(
        "meta-mono inline-flex h-5 shrink-0 items-center gap-1 rounded-md px-1.5 text-[11px] whitespace-nowrap",
        due
          ? "signal-chip [--chip:var(--scheduled)] font-medium"
          : "bg-muted/70 text-muted-foreground",
        className,
      )}
    >
      {due ? <BellRing className="size-3 shrink-0" /> : <AlarmClock className="size-3 shrink-0 text-scheduled" />}
      {label}
      {rule && <Repeat aria-label={`循环：${rule}`} className="size-3 shrink-0 opacity-80" />}
    </span>
  );
}

/** Compact snooze button menu for due items in detail panel or rows. */
export function SnoozeMenu({
  itemId,
  align = "end",
  children,
}: {
  itemId: number;
  align?: "start" | "center" | "end";
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const now = useNow();
  const options = snoozePresets(now);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{children}</PopoverTrigger>
      <PopoverContent align={align} className="w-44 p-1.5" onClick={(e) => e.stopPropagation()}>
        <div className="px-2 py-1 text-[11px] font-medium text-muted-foreground">稍后提醒</div>
        {options.map((opt) => (
          <button
            key={opt.label}
            type="button"
            onClick={() => {
              setOpen(false);
              void snoozeItem(itemId, opt.at);
            }}
            className="flex h-7 w-full items-center justify-between rounded-sm px-2 text-xs hover:bg-accent hover:text-foreground"
          >
            <span>{opt.label}</span>
            <span className="meta-mono text-[11px] text-muted-foreground">{formatScheduled(opt.at, now).split(" ").at(-1)}</span>
          </button>
        ))}
      </PopoverContent>
    </Popover>
  );
}

export { isItemDue };
