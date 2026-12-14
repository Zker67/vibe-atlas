import { useEffect, useMemo, useRef, useState, type ReactElement, type ReactNode } from "react";
import {
  AlarmClock,
  AppWindow,
  ArrowLeftToLine,
  Bot,
  ArrowRightFromLine,
  ArrowRightLeft,
  BellRing,
  ChevronRight,
  CircleDashed,
  Clock,
  Copy,
  CornerLeftUp,
  FileText,
  Folder,
  Globe,
  Link2,
  Maximize2,
  NotebookPen,
  Pencil,
  Play,
  Plus,
  Repeat,
  Shapes,
  X,
  type LucideIcon,
} from "lucide-react";
import type { Item, ItemStatus, ItemType, Rounds, Session } from "@/mygo";
import { errorMessage } from "@/lib/api";
import { useDebouncedSave } from "@/lib/debounce";
import { isComposing } from "@/lib/keys";
import { statusInfo, STATUSES, TYPES, UNSORTED } from "@/lib/labels";
import { stageFaded } from "@/lib/project-sort";
import { Glide, useChangedOnce, useEntrance } from "@/lib/motion";
import { parseRepeat, repeatLabel } from "@/lib/repeat";
import { duration, formatScheduled, formatTime, fullTime, isItemDue, scheduledBadge, useNow } from "@/lib/time";
import { ancestors, buildForest } from "@/lib/tree";
import { cn } from "@/lib/utils";
import { MarkdownEditor } from "@/components/editor/markdown-editor";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { InputGroup, InputGroupInput } from "@/components/ui/input-group";
import { Kbd } from "@/components/ui/kbd";
import { Popover, PopoverAnchor, PopoverContent } from "@/components/ui/popover";
import { Scroller } from "@/components/ui/scroller";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import {
  copyItem,
  itemRounds,
  moveItemToProject,
  openDeeplink,
  openLink,
  scheduleItem,
  select,
  setItemDeeplink,
  setItemModule,
  setItemNote,
  setItemStatus,
  setItemTitle,
  setItemType,
  unscheduleItem,
  useAtlas,
  useLinkSource,
  useOrgProjects,
} from "@/state/atlas";
import { askSchedule, openAiChanges } from "@/state/dialogs";
import { openImmersive, useImmersive } from "@/state/immersive";
import { rememberSession, sessionLabel, useSessionLook } from "@/state/sessions";
import { AgentIcon } from "./agent-icon";
import { DeleteButton } from "./delete-button";
import { DepField } from "./dep-field";
import { ModuleIcon } from "./entity-icon";
import { IconButton } from "./icon-button";
import { aiChangeText, TypeChip } from "./item-marks";
import { useEditingReport } from "@/state/editing";
import { confirmDeleteItem } from "./queue";
import { SchedulePopover, SnoozeMenu } from "./schedule-popover";
import { SelectionDetail } from "./selection-detail";
import { SessionPicker } from "./session-picker";

/** The panel beside the queue: the selected item, to edit; several selected, what to do to them all. */
export function ItemDetail() {
  const many = useAtlas((s) => s.selectedIds.size > 1);
  const item = useAtlas((s) => s.items.find((i) => i.id === s.selectedId));
  // Fades in between nothing, one item and several; from one item to another it changes at once.
  const box = useRef<HTMLDivElement>(null);
  useEntrance(box, many ? "many" : item ? "one" : "none");
  return (
    <div ref={box} className="h-full min-h-0 animate-in fade-in-0 duration-200">
      {many ? (
        <SelectionDetail />
      ) : !item ? (
        <DetailEmpty />
      ) : (
        // A new key per item: the fields and the editor start over with its text.
        <Detail key={item.id} item={item} />
      )}
    </div>
  );
}

const KEYS: [string, string][] = [
  ["↑ ↓", "选择上一条、下一条"],
  ["Shift+↑ ↓", "连续多选，也可以按住 Ctrl / Shift 点选"],
  ["Ctrl+A", "全选"],
  ["D", "标为完成，或重新打开"],
  ["S", "开始进行，或退回待办"],
  ["C", "复制给 AI"],
  ["O", "打开链接"],
  ["Enter", "编辑标题"],
  ["Delete", "删除"],
  ["N", "新增一条"],
];

function DetailEmpty() {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-4 p-6 text-muted-foreground">
      <p>选中一条改进点，在这里补充备注和链接。</p>
      <dl className="grid grid-cols-[auto_1fr] items-center gap-x-3 gap-y-1.5 text-xs">
        {KEYS.map(([key, what]) => (
          <div key={key} className="contents">
            <dt className="justify-self-end">
              <Kbd>{key}</Kbd>
            </dt>
            <dd>{what}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

function Detail({ item }: { item: Item }) {
  return (
    <div className="flex h-full min-h-0 flex-col">
      <Scroller className="flex-1" viewportClassName="flex flex-col gap-3 px-4 pt-3">
        {item.parentId !== 0 && <ParentPath item={item} />}
        <div className="flex items-start gap-2">
          <TitleField item={item} />
          <div className="-mr-1.5 flex shrink-0 items-center gap-0.5 pt-1">
            <IconButton label="复制给 AI" shortcut="C" onClick={() => void copyItem(item.id)}>
              <Copy />
            </IconButton>
            <MoveMenu item={item} />
            <DeleteButton onDelete={(purge) => confirmDeleteItem(item, purge)} />
            <span aria-hidden className="mx-1 h-4 w-px bg-border" />
            <IconButton label="关闭" shortcut="Esc" onClick={() => select(0)}>
              <X />
            </IconButton>
          </div>
        </div>
        {/* By use: where it stands and when, what kind it is, and what it is tied to. */}
        <div className="flex flex-col gap-2 pb-1">
          <dl aria-label="进度" className={PROPS_GRID}>
            <Prop label="状态" icon={CircleDashed}>
              <StatusSegments item={item} />
            </Prop>
            <Prop label="时间" icon={Clock} top>
              <Timeline item={item} />
            </Prop>
          </dl>
          <div aria-hidden className="h-px bg-border/60" />
          <dl aria-label="归类" className={PROPS_GRID}>
            <Prop label="类型" icon={Shapes}>
              <TypePicker value={item.type} onPick={(type) => void setItemType(item.id, type)} />
            </Prop>
            <Prop label="模块" icon={Folder}>
              <ModuleSelect item={item} />
            </Prop>
          </dl>
          <div aria-hidden className="h-px bg-border/60" />
          <dl aria-label="关联" className={PROPS_GRID}>
            <Prop label="链接" icon={Link2}>
              <LinkField item={item} />
            </Prop>
            <Prop label="前置" icon={ArrowLeftToLine} top>
              <DepField item={item} side="before" />
            </Prop>
            <Prop label="后续" icon={ArrowRightFromLine} top>
              <DepField item={item} side="after" />
            </Prop>
          </dl>
        </div>
        <NoteField item={item} />
      </Scroller>
    </div>
  );
}

/** The two columns of a group of properties: names on the left, values on the right. */
const PROPS_GRID = "grid grid-cols-[3.75rem_minmax(0,1fr)] items-center gap-x-2 gap-y-1";

/** One row of the properties: its name, faint, on the left; its value on the right. */
export function Prop({ label, icon: Icon, top, children }: { label: string; icon: LucideIcon; top?: boolean; children: ReactNode }) {
  return (
    <div className="contents">
      <dt className={cn("flex h-7 items-center gap-1.5 text-xs text-muted-foreground", top && "self-start")}>
        <Icon className="size-3.5 shrink-0" />
        {label}
      </dt>
      <dd className="min-w-0">{children}</dd>
    </div>
  );
}

/** The items above this one, the top-level one first; a click opens one. */
function ParentPath({ item }: { item: Item }) {
  const items = useAtlas((s) => s.items);
  const path = useMemo(() => ancestors(buildForest(items), item.id), [items, item.id]);
  if (path.length === 0) return null;
  return (
    <nav aria-label="上级改进点" className="-mb-2 flex min-w-0 items-center gap-0.5 text-xs text-muted-foreground">
      <CornerLeftUp className="mr-1 size-3 shrink-0" />
      {path.map((p, i) => (
        <span key={p.id} className="flex min-w-0 items-center gap-0.5">
          {i > 0 && <ChevronRight className="size-3 shrink-0 opacity-60" />}
          <button
            type="button"
            onClick={() => select(p.id)}
            className="max-w-48 truncate rounded-sm px-1 py-0.5 hover:bg-accent hover:text-foreground"
          >
            {p.title}
          </button>
        </span>
      ))}
    </nav>
  );
}

/** The signal color each status fills its segment with. */
export const STATUS_CHIP: Record<ItemStatus, string> = {
  todo: "[--chip:var(--muted-foreground)]",
  scheduled: "[--chip:var(--scheduled)]",
  doing: "[--chip:var(--doing)]",
  done: "[--chip:var(--done)]",
};

/** The item's status as four segments, 待办 | 定时 | 进行中 | 完成: picking 定时 opens the time picker. */
function StatusSegments({ item }: { item: Item }) {
  return (
    <StatusPicker
      value={item.status}
      onPick={(status) => {
        if (status === "scheduled") {
          askSchedule({ ids: [item.id], currentAt: item.scheduledAt, currentRepeat: item.repeat });
        } else {
          void setItemStatus(item.id, status);
        }
      }}
    />
  );
}

/** Three segments, 待办 | 进行中 | 完成, value lit, none for a mix: a click on another picks it. */
export function StatusPicker({ value, onPick }: { value: ItemStatus | null; onPick(status: ItemStatus): void }) {
  const options = STATUSES.map((s) => ({ ...s, chip: STATUS_CHIP[s.value] }));
  return <Segments label="状态" options={options} value={value} onPick={onPick} />;
}

/** Three segments, 改进 | bug | 新需求, value lit, none for a mix: a click on another picks it. */
export function TypePicker({ value, onPick }: { value: ItemType | null; onPick(type: ItemType): void }) {
  return <Segments label="类型" options={TYPES} value={value} onPick={onPick} />;
}

/** A row of segments, the one of value lit in its signal color: a click on another picks it. */
export function Segments<T extends string>({
  label,
  options,
  value,
  onPick,
  className,
}: {
  label: string;
  options: { value: T; label: string; icon: LucideIcon; chip: string }[];
  value: T | null;
  onPick(value: T): void;
  className?: string;
}) {
  return (
    <div role="group" aria-label={label} className={cn("relative inline-flex h-7 max-w-full items-center gap-0.5 rounded-lg bg-muted p-0.5", className)}>
      <Glide className="signal-chip" />
      {options.map((s) => {
        const on = s.value === value;
        return (
          <button
            key={s.value}
            type="button"
            aria-pressed={on}
            onClick={() => {
              if (!on) onPick(s.value);
            }}
            className={cn(
              "relative inline-flex h-6 items-center gap-1 rounded-md px-1.5 text-xs font-medium whitespace-nowrap text-muted-foreground transition-[color,background-color,box-shadow] duration-200 hover:bg-background/60 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none",
              on && cn("signal-text hover:bg-transparent", s.chip),
            )}
          >
            <s.icon className={cn("size-3.5 transition-opacity", !on && "opacity-60")} />
            {s.label}
          </button>
        );
      })}
    </div>
  );
}

/**
 * When the item was made, started and done, as a small timeline: each step
 * with how long it took since the one before, and how long it has been
 * going while it is in progress. A time shows in full under the pointer.
 * The schedule is its last step, set and changed right there.
 */
function Timeline({ item }: { item: Item }) {
  const now = useNow();
  const steps: { label: string; at: number; icon: LucideIcon; text: string; note?: string }[] = [
    { label: "创建", at: item.createdAt, icon: statusInfo("todo").icon, text: "text-muted-foreground" },
  ];
  if (item.startedAt) {
    steps.push({ ...STEP_LOOK.doing, label: "开始", at: item.startedAt, note: `等了 ${duration(item.createdAt, item.startedAt)}` });
  }
  if (item.doneAt) {
    const from = item.startedAt || item.createdAt;
    steps.push({ ...STEP_LOOK.done, label: "完成", at: item.doneAt, note: `${item.startedAt ? "用时" : "历时"} ${duration(from, item.doneAt)}` });
  } else if (item.status === "doing" && item.startedAt) {
    steps.push({ label: "现在", at: 0, icon: CircleDashed, text: "text-doing", note: `已进行 ${duration(item.startedAt, now)}` });
  }
  const scheduled = item.status === "scheduled" && item.scheduledAt > 0;
  const schedulable = item.status !== "done";

  return (
    <ol aria-label="时间" className="flex flex-col text-xs">
      {steps.map((s, i) => (
        <li key={s.label} className="relative flex h-7 items-center gap-2 px-1.5">
          {(i < steps.length - 1 || schedulable) && <Connector />}
          <s.icon className={cn("size-3.5 shrink-0", s.text)} />
          <span className="shrink-0 text-muted-foreground">{s.label}</span>
          {s.at > 0 && (
            <Tooltip>
              <TooltipTrigger asChild>
                <time dateTime={new Date(s.at).toISOString()} className="meta-mono shrink-0 text-foreground/90">
                  {formatTime(s.at, now)}
                </time>
              </TooltipTrigger>
              <TooltipContent className="meta-mono">{fullTime(s.at)}</TooltipContent>
            </Tooltip>
          )}
          {s.note && <span className="ml-auto min-w-0 truncate text-muted-foreground">{s.note}</span>}
        </li>
      ))}
      {scheduled ? <ScheduleStep item={item} now={now} /> : schedulable && !item.repeat && <AddScheduleStep item={item} />}
      {item.repeat && <RepeatStep item={item} now={now} />}
      {item.aiChange && (
        <li className="relative flex h-7 items-center gap-2 px-1.5">
          <Bot className="size-3.5 shrink-0 text-muted-foreground" />
          <span className="min-w-0 truncate text-muted-foreground" title={fullTime(item.aiChange.at)}>
            {aiChangeText(item.aiChange, now)}
          </span>
          <button
            type="button"
            className="ml-auto shrink-0 rounded-sm px-1 text-xs text-muted-foreground transition-colors hover:text-foreground"
            onClick={() => openAiChanges({ target: "item", targetId: item.id, title: item.title })}
          >
            查看
          </button>
        </li>
      )}
    </ol>
  );
}

/** The short line from one step's icon down to the next. */
function Connector() {
  return <span aria-hidden className="absolute top-[22px] left-[12.5px] h-3 w-px bg-border" />;
}

/** The schedule as the timeline's last step: the time opens the picker; due, it offers 开始 and 稍后. */
function ScheduleStep({ item, now }: { item: Item; now: number }) {
  const due = isItemDue(item, now);
  const target = formatScheduled(item.scheduledAt, now);
  const badge = scheduledBadge(item.scheduledAt, now).label;
  return (
    <li className="relative flex h-7 items-center gap-2 px-1.5">
      {due ? <BellRing className="size-3.5 shrink-0 text-scheduled" /> : <Clock className="size-3.5 shrink-0 text-scheduled" />}
      <span className="shrink-0 text-muted-foreground">定时</span>
      <SchedulePopover
        value={item.scheduledAt}
        repeat={item.repeat}
        onPick={(at, repeat) => void scheduleItem(item.id, at, repeat)}
        onClear={() => void unscheduleItem(item.id)}
      >
        <button
          type="button"
          title={`${fullTime(item.scheduledAt)}，点击修改`}
          className={cn(
            "meta-mono -mx-1 inline-flex h-6 shrink-0 items-center rounded-md px-1 transition-colors focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none",
            due ? "signal-chip [--chip:var(--scheduled)] font-medium hover:opacity-90" : "text-foreground/90 hover:bg-muted",
          )}
        >
          {target}
        </button>
      </SchedulePopover>
      <span className="ml-auto flex min-w-0 items-center gap-1">
        {due ? (
          <>
            <Button size="sm" className="h-6 px-2 text-xs" onClick={() => void setItemStatus(item.id, "doing")}>
              <Play className="size-3" />
              开始
            </Button>
            <SnoozeMenu itemId={item.id} align="end">
              <Button variant="outline" size="sm" className="h-6 px-2 text-xs">
                稍后
              </Button>
            </SnoozeMenu>
          </>
        ) : (
          badge !== target && <span className="min-w-0 truncate text-muted-foreground">{badge}</span>
        )}
        <Tooltip>
          <TooltipTrigger asChild>
            <button
              type="button"
              aria-label="取消定时"
              onClick={() => void unscheduleItem(item.id)}
              className="grid size-6 shrink-0 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
            >
              <X className="size-3.5" />
            </button>
          </TooltipTrigger>
          <TooltipContent>{item.repeat ? "取消定时和循环，退回待办" : "取消定时，退回待办"}</TooltipContent>
        </Tooltip>
      </span>
    </li>
  );
}

/**
 * A recurring item's rule under its schedule: the rule opens the picker;
 * how many rounds it finished, of how many when it has a count, the last
 * ones under the pointer. Done, its last round is behind it: the rule
 * stays to read, and set again it starts over.
 */
function RepeatStep({ item, now }: { item: Item; now: number }) {
  // Fetched again whenever the item changes: a round finished or taken back changes it.
  const [loaded, setLoaded] = useState<{ id: number; at: number; rounds: Rounds } | null>(null);
  const { id, updatedAt } = item;
  useEffect(() => {
    let live = true;
    void itemRounds(id).then((r) => {
      if (live && r) setLoaded({ id, at: updatedAt, rounds: r });
    });
    return () => {
      live = false;
    };
  }, [id, updatedAt]);
  const rounds = loaded?.id === id ? loaded.rounds : null;
  const last = rounds?.recent[0];
  const ended = item.status === "done";
  const count = parseRepeat(item.repeat)?.count ?? 0;
  return (
    <li className="relative flex h-7 items-center gap-2 px-1.5">
      <Repeat className={cn("size-3.5 shrink-0", ended ? "text-muted-foreground" : "text-scheduled")} />
      <span className="shrink-0 text-muted-foreground">循环</span>
      <SchedulePopover
        value={item.scheduledAt}
        repeat={item.repeat}
        onPick={(at, repeat) => void scheduleItem(item.id, at, repeat)}
        onClear={ended ? undefined : () => void unscheduleItem(item.id)}
      >
        <button
          type="button"
          title={ended ? "循环已结束，点击重新设置" : "点击修改循环"}
          className="-mx-1 inline-flex h-6 min-w-0 items-center truncate rounded-md px-1 text-foreground/90 transition-colors hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
        >
          {repeatLabel(item.repeat)}
        </button>
      </SchedulePopover>
      {rounds && (
        <Tooltip>
          <TooltipTrigger asChild>
            <span className="ml-auto shrink-0 text-muted-foreground">
              {ended
                ? `循环已结束，共完成 ${rounds.thisRule} 轮`
                : count
                  ? `已完成 ${rounds.thisRule} 轮 / 共 ${count} 次`
                  : rounds.total
                    ? `已完成 ${rounds.total} 轮`
                    : "还没完成过"}
            </span>
          </TooltipTrigger>
          <TooltipContent className="flex flex-col gap-0.5">
            {last ? (
              <>
                <span>上次 {formatTime(last.doneAt, now)}</span>
                {rounds.recent.slice(1, 5).map((r) => (
                  <span key={r.doneAt} className="meta-mono text-muted-foreground">
                    {fullTime(r.doneAt)}
                  </span>
                ))}
              </>
            ) : (
              "完成一轮后，这条会回到定时、排到下一次；设了结束条件的，最后一轮完成后才真正完成"
            )}
          </TooltipContent>
        </Tooltip>
      )}
    </li>
  );
}

/** A faint last step on an unfinished item's timeline that opens the schedule picker. */
function AddScheduleStep({ item }: { item: Item }) {
  return (
    <li className="relative flex h-7 items-center gap-2 px-1.5">
      <AlarmClock className="size-3.5 shrink-0 text-muted-foreground/70" />
      <SchedulePopover value={0} onPick={(at, repeat) => void scheduleItem(item.id, at, repeat)}>
        <button
          type="button"
          className="-mx-1 inline-flex h-6 items-center rounded-md px-1 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
        >
          设置定时
        </button>
      </SchedulePopover>
    </li>
  );
}

const STEP_LOOK = {
  doing: { icon: statusInfo("doing").icon, text: statusInfo("doing").text },
  done: { icon: statusInfo("done").icon, text: statusInfo("done").text },
};

/** Moves the item to another project, picked from a menu; gone when there is none. */
function MoveMenu({ item }: { item: Item }) {
  const projects = useOrgProjects();
  const others = projects.filter((p) => p.id !== item.projectId);
  if (others.length === 0) return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <IconButton label="移到其他项目">
          <ArrowRightLeft />
        </IconButton>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="max-h-80 w-48 overflow-y-auto">
        <DropdownMenuLabel>移到其他项目</DropdownMenuLabel>
        {others.map((p) => (
          <DropdownMenuItem key={p.id} onSelect={() => void moveItemToProject(item.id, p.id)}>
            <span className={cn("truncate", stageFaded(p.stage) && "text-muted-foreground")}>{p.name}</span>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** The title, edited in place: Enter saves, Escape gives the edit up. */
function TitleField({ item }: { item: Item }) {
  const [draft, setDraft] = useState(item.title);
  const editing = useRef(false);
  useEffect(() => {
    if (!editing.current) setDraft(item.title);
  }, [item.title]);

  const save = () => {
    const text = draft.trim();
    if (!text || text === item.title) {
      setDraft(item.title);
      return;
    }
    void setItemTitle(item.id, text).then((saved) => setDraft(saved?.title ?? item.title));
  };

  return (
    <textarea
      data-item-title
      value={draft}
      rows={1}
      maxLength={300}
      aria-label="标题"
      className="field-sizing-content -mx-1.5 min-w-0 flex-1 resize-none rounded-md bg-transparent px-1.5 py-1 text-lg leading-snug font-semibold outline-none transition-[background-color,box-shadow] duration-200 hover:bg-muted/60 focus-visible:bg-transparent focus-visible:ring-3 focus-visible:ring-ring/30"
      onFocus={() => (editing.current = true)}
      onBlur={() => {
        editing.current = false;
        save();
      }}
      onChange={(e) => setDraft(e.target.value.replace(/\s*\n\s*/g, " "))}
      onKeyDown={(e) => {
        if (isComposing(e)) return;
        if (e.key === "Enter") {
          e.preventDefault();
          e.currentTarget.blur();
        } else if (e.key === "Escape") {
          e.preventDefault();
          setDraft(item.title);
          editing.current = false;
          // Blur after React applied the reverted text, so nothing saves.
          const el = e.currentTarget;
          requestAnimationFrame(() => el.blur());
        }
      }}
    />
  );
}

/** A select that reads as its value, and shows it is one under the pointer. */
export const QUIET_TRIGGER =
  "h-7 max-w-full border-transparent bg-transparent px-1.5 hover:bg-muted aria-expanded:bg-muted dark:bg-transparent dark:hover:bg-muted [&>svg:last-child]:opacity-50";

export function TypeSelect({ item }: { item: Item }) {
  return (
    <Select value={item.type} onValueChange={(v) => void setItemType(item.id, v as ItemType)}>
      <SelectTrigger size="sm" aria-label="类型" className={QUIET_TRIGGER}>
        <SelectValue>
          <TypeChip type={item.type} />
        </SelectValue>
      </SelectTrigger>
      <SelectContent>
        {TYPES.map((t) => (
          <SelectItem key={t.value} value={t.value}>
            <t.icon className={t.text} />
            {t.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function ModuleSelect({ item }: { item: Item }) {
  const modules = useAtlas((s) => s.modules);
  const current = modules.find((m) => m.id === item.moduleId);
  return (
    <Select value={String(item.moduleId)} onValueChange={(v) => void setItemModule(item.id, Number(v))}>
      <SelectTrigger size="sm" aria-label="模块" className={QUIET_TRIGGER}>
        <SelectValue>
          {current ? (
            <span className="flex min-w-0 items-center gap-1.5">
              <ModuleIcon module={current} className="size-3.5 text-muted-foreground" />
              <span className="truncate">{current.name}</span>
            </span>
          ) : (
            <span className="text-muted-foreground">选择模块</span>
          )}
        </SelectValue>
      </SelectTrigger>
      <SelectContent>
        <SelectItem value="0">{UNSORTED}</SelectItem>
        {modules.map((m) => (
          <SelectItem key={m.id} value={String(m.id)}>
            <ModuleIcon module={m} className="size-3.5 text-muted-foreground" />
            {m.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function decoded(s: string): string {
  try {
    return decodeURIComponent(s);
  } catch {
    return s;
  }
}

/** How a link shows: a web link as its site and path, a local file as its name, others as they are. */
function linkLook(link: string): { icon: LucideIcon; text: string } {
  if (/^file:/i.test(link)) {
    const path = decoded(link.replace(/^file:\/*/i, "")).replace(/\/+$/, "");
    return { icon: FileText, text: path.split("/").pop() || path };
  }
  if (/^https?:/i.test(link)) {
    try {
      const u = new URL(link);
      return { icon: Globe, text: u.host + decoded(u.pathname.replace(/\/$/, "")) };
    } catch {
      // Not a URL the browser reads: shown as it is.
    }
  }
  return { icon: AppWindow, text: link };
}

/**
 * The link the item is bound to. Unbound, it is a faint 「添加链接」, or the
 * card of the link it takes from an item above, saying so, with an edit
 * that gives this one its own; bound, a card that opens it, with edit and
 * unbind under the pointer. The field
 * saves on Enter or when it loses the keyboard; a link the app refuses
 * stays in the field, with why.
 */
function LinkField({ item }: { item: Item }) {
  const [draft, setDraft] = useState(item.deeplink);
  const [error, setError] = useState("");
  const [open, setOpen] = useState(false);
  const editing = useRef(false);
  const source = useLinkSource(item.id);
  const session = useSessionLook(source?.deeplink ?? "");
  // Sessions to pick from, once a source is set in the settings.
  const sessionSource = useAtlas((s) => s.settings?.sessionSource ?? "");
  const folder = useAtlas((s) => s.projects.find((p) => p.id === s.projectId)?.folderPath ?? "");
  const [picking, setPicking] = useState(false);
  useEffect(() => {
    if (!editing.current) setDraft(item.deeplink);
  }, [item.deeplink]);

  const save = async (value: string) => {
    if (value.trim() === item.deeplink) {
      setDraft(item.deeplink);
      setError("");
      setOpen(false);
      return;
    }
    try {
      const saved = await setItemDeeplink(item.id, value);
      setDraft(saved.deeplink);
      setError("");
      setOpen(false);
    } catch (e) {
      setError(errorMessage(e));
    }
  };

  const pickSession = (s: Session) => {
    rememberSession(s);
    setPicking(false);
    void save(s.link);
  };
  /** The field, with the list of sessions to pick from opening under it. */
  const withPicker = (field: ReactElement) =>
    sessionSource ? (
      <Popover open={picking} onOpenChange={setPicking}>
        <PopoverAnchor asChild>{field}</PopoverAnchor>
        <PopoverContent align="start" className="w-[26rem] gap-0 p-0 pt-0.5">
          <SessionPicker source={sessionSource} folder={folder} onPick={pickSession} onClose={() => setPicking(false)} />
        </PopoverContent>
      </Popover>
    ) : (
      field
    );
  // Once it changed from what it was as the item opened, what it shows now fades in.
  const shows = open || error ? "field" : source ? "card" : "add";
  const fade = useChangedOnce(shows) && "animate-in fade-in-0 duration-150";

  if (!open && !error) {
    if (!source) {
      return withPicker(
        <div className={cn("flex min-w-0 items-center gap-0.5", fade)}>
          <Button variant="ghost" size="sm" className="h-7 px-1.5 font-normal text-muted-foreground" onClick={() => setOpen(true)}>
            <Plus />
            添加链接
          </Button>
          {sessionSource && (
            <Button variant="ghost" size="sm" className="h-7 px-1.5 font-normal text-muted-foreground" onClick={() => setPicking(true)}>
              <AgentIcon agent={sessionSource} />
              选择会话
            </Button>
          )}
        </div>,
      );
    }
    const link = source.deeplink;
    // Taken from an item above: this one has no link of its own to unbind.
    const from = source.id !== item.id ? source.title : "";
    const look = linkLook(link);
    const label = session ? sessionLabel(session) : look.text;
    return withPicker(
      <div className={cn("group/link relative flex min-w-0 items-center", fade)}>
        <Tooltip>
          <TooltipTrigger asChild>
            <button
              type="button"
              onClick={() => openDeeplink(item.id)}
              className={cn(
                "flex h-7 min-w-0 flex-1 items-center gap-1.5 rounded-md px-1.5 text-left transition-colors duration-200 hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none",
                sessionSource ? "pr-20" : "pr-14",
              )}
            >
              {session ? <AgentIcon agent={session.agent} /> : <look.icon className="size-3.5 shrink-0 text-muted-foreground" />}
              <span className="truncate">{label}</span>
              {from && <span className="max-w-32 shrink-0 truncate text-xs text-muted-foreground">沿用「{from}」</span>}
            </button>
          </TooltipTrigger>
          <TooltipContent className="max-w-80 break-all">
            {from && <span className="block opacity-70">沿用「{from}」的链接</span>}
            打开 {session ? label : link}
            <span className="ml-1.5 opacity-60">O</span>
            {session && <span className="block opacity-60">{link}</span>}
          </TooltipContent>
        </Tooltip>
        <div className="absolute right-0.5 flex items-center gap-0.5 opacity-0 transition-opacity duration-200 group-focus-within/link:opacity-100 group-hover/link:opacity-100">
          {sessionSource && (
            <IconButton size="icon-xs" label={from ? "为这一条单独选择会话" : "改成另一个会话"} onClick={() => setPicking(true)}>
              <AgentIcon agent={sessionSource} className="size-3" />
            </IconButton>
          )}
          <IconButton size="icon-xs" label={from ? "为这一条单独设置链接" : "编辑链接"} onClick={() => setOpen(true)}>
            <Pencil />
          </IconButton>
          {!from && (
            <IconButton
              size="icon-xs"
              label="解除链接"
              onClick={() => {
                setDraft("");
                void save("");
              }}
            >
              <X />
            </IconButton>
          )}
        </div>
      </div>,
    );
  }

  return (
    <div className={cn("flex flex-col gap-1", fade)}>
      <InputGroup className="h-7">
        <InputGroupInput
          autoFocus
          value={draft}
          placeholder="AI 对话、网页或本地文件的链接"
          aria-label="链接"
          aria-invalid={!!error}
          spellCheck={false}
          onFocus={() => (editing.current = true)}
          onBlur={() => {
            editing.current = false;
            void save(draft);
          }}
          onChange={(e) => {
            setDraft(e.target.value);
            setError("");
          }}
          onKeyDown={(e) => {
            if (isComposing(e)) return;
            if (e.key === "Enter") {
              e.preventDefault();
              e.currentTarget.blur();
            } else if (e.key === "Escape") {
              e.preventDefault();
              setDraft(item.deeplink);
              setError("");
              editing.current = false;
              const el = e.currentTarget;
              requestAnimationFrame(() => el.blur());
            }
          }}
        />
      </InputGroup>
      {error && <p className="px-1 text-xs text-destructive">{error}</p>}
    </div>
  );
}

/**
 * The notes, in the live preview editor; they save as the user pauses. They
 * also open in the immersive dialog, to write at length without the rest
 * around (immersive-note.tsx).
 */
function NoteField({ item }: { item: Item }) {
  const saving = useRef<Promise<unknown>>(Promise.resolve());
  const { schedule, flush } = useDebouncedSave((note) => {
    // The item may be gone meanwhile, deleted or moved to another project.
    if (useAtlas.getState().items.some((i) => i.id === item.id)) saving.current = setItemNote(item.id, note);
  });
  // While the user writes here, AI apps may not change the notes.
  const editing = useEditingReport("note", item.id, () => {
    flush();
    return saving.current;
  });
  // Bumped as the dialog closes: the editor starts over with the notes written there.
  const round = useImmersive((s) => s.round);
  // The dialog starts from the notes saved: what still waits is saved first.
  const expand = async () => {
    flush();
    await saving.current;
    openImmersive();
  };

  return (
    <section aria-label="备注" className="mb-3 flex min-h-40 flex-1 flex-col gap-1" {...editing}>
      <h3 className="flex h-6 items-center gap-1.5 text-xs font-medium text-muted-foreground">
        <NotebookPen className="size-3.5" />
        备注
        <IconButton label="沉浸式编辑" size="icon-xs" className="ml-auto text-muted-foreground" onClick={() => void expand()}>
          <Maximize2 />
        </IconButton>
      </h3>
      <MarkdownEditor
        key={round}
        value={item.note}
        className="-mx-2.5 flex-1 rounded-lg border border-transparent px-2.5 py-1.5 transition-[background-color,border-color,box-shadow] duration-200 hover:bg-muted/50 focus-within:border-ring focus-within:bg-transparent focus-within:ring-3 focus-within:ring-ring/30"
        placeholder="用 Markdown 写，边写边预览；输入 / 插入格式"
        onChange={schedule}
        onBlur={flush}
        onOpenLink={openLink}
      />
    </section>
  );
}
