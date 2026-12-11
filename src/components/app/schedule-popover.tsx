import { useState, type KeyboardEvent, type ReactNode } from "react";
import { AlarmClock, BellRing, CalendarClock, CalendarDays, ChevronLeft, ChevronRight, Clock, X } from "lucide-react";
import { formatScheduled, fullTime, isItemDue, schedulePresets, scheduledBadge, snoozePresets, useNow } from "@/lib/time";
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

/** Shared body for picking a one-shot schedule time, with quick presets and a 24-hour custom time. */
function SchedulePickerBody({
  currentAt,
  onPick,
  onClear,
}: {
  currentAt: number;
  onPick(at: number): void;
  onClear?: () => void;
}) {
  const now = useNow();
  const base = currentAt > now ? currentAt : now + 60 * 60_000;
  const [day, setDay] = useState(() => midnight(base));
  const [clock, setClock] = useState(() => {
    const d = new Date(base);
    return clockText(d.getHours() * 60 + d.getMinutes());
  });
  const [calendar, setCalendar] = useState(false);
  const presets = schedulePresets(now);

  const today = midnight(now);
  const minutes = parseClock(clock);
  const at = minutes === null ? 0 : new Date(day).setHours(Math.floor(minutes / 60), minutes % 60, 0, 0);
  const past = at > 0 && at <= now;
  const ok = at > 0 && !past;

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
      {/* One height for both, so swapping them never resizes the popover. */}
      <div className="h-52">
        {calendar ? (
          <MiniCalendar
            value={day}
            now={now}
            onPick={(d) => {
              setDay(d);
              setCalendar(false);
            }}
          />
        ) : (
          <div className="flex flex-col gap-0.5">
            {presets.map((p) => (
              <button
                key={p.label}
                type="button"
                onClick={() => onPick(p.at)}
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
          if (ok) onPick(at);
        }}
      >
        <div className="text-xs font-medium text-muted-foreground">自定义时间</div>
        <div className="flex items-center gap-1.5">
          <div className="flex h-7 min-w-0 flex-1 items-center rounded-md border border-input">
            <button
              type="button"
              aria-label="前一天"
              disabled={day <= today}
              onClick={() => setDay((d) => addDays(d, -1))}
              className="grid h-full w-6 shrink-0 place-items-center rounded-l-md text-muted-foreground hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-30"
            >
              <ChevronLeft className="size-3.5" />
            </button>
            <button
              type="button"
              onClick={() => setCalendar((c) => !c)}
              className="h-full min-w-0 flex-1 truncate text-center text-xs tabular-nums hover:bg-accent/60"
            >
              {dayText(day, now)}
            </button>
            <button
              type="button"
              aria-label="后一天"
              onClick={() => setDay((d) => addDays(d, 1))}
              className="grid h-full w-6 shrink-0 place-items-center text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <ChevronRight className="size-3.5" />
            </button>
            <button
              type="button"
              aria-label="选择日期"
              aria-expanded={calendar}
              title="选择日期"
              onClick={() => setCalendar((c) => !c)}
              className={cn(
                "grid h-full w-6 shrink-0 place-items-center rounded-r-md border-l border-input text-muted-foreground hover:bg-accent hover:text-foreground",
                calendar && "bg-accent text-foreground",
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
          <span className={cn("text-[11px]", past || minutes === null ? "text-destructive" : "text-muted-foreground")}>
            {minutes === null ? "时间格式如 18:30" : past ? "这个时间已过" : scheduledBadge(at, now).label}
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
  onPick,
  onClear,
  align = "start",
  children,
}: {
  value: number;
  onPick(at: number): void;
  onClear?: () => void;
  align?: "start" | "center" | "end";
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{children}</PopoverTrigger>
      <PopoverContent align={align} className="w-72 p-2.5">
        <SchedulePickerBody
          key={value}
          currentAt={value}
          onPick={(at) => {
            setOpen(false);
            onPick(at);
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
      <DialogContent className="w-80 gap-3 p-4">
        <DialogHeader className="gap-1">
          <DialogTitle className="flex items-center gap-2 text-sm">
            <CalendarClock className="size-4 text-scheduled" />
            {req?.title ?? (count > 1 ? `为 ${count} 条改进点设置定时` : req?.currentAt ? "修改定时" : "设置定时")}
          </DialogTitle>
          <DialogDescription className="text-xs">
            到时间会弹出桌面通知并高亮提醒，不会自动切换为「进行中」。
          </DialogDescription>
        </DialogHeader>
        {req && (
          <SchedulePickerBody
            key={`${req.ids.join(",")}-${req.currentAt ?? 0}`}
            currentAt={req.currentAt ?? 0}
            onPick={(at) => {
              const ids = req.ids;
              closeSchedule();
              if (ids.length === 1) void scheduleItem(ids[0]!, at);
              else if (ids.length > 1) void scheduleItems(ids, at);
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
  item: { status: string; scheduledAt: number };
  now: number;
  className?: string;
}) {
  if (item.status !== "scheduled" || !item.scheduledAt) return null;
  const { due, label } = scheduledBadge(item.scheduledAt, now);
  return (
    <span
      title={fullTime(item.scheduledAt)}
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
