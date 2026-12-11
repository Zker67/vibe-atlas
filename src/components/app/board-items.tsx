import { useMemo, useState, type ReactNode } from "react";
import { AlarmClock, ChevronRight, ListChecks, Play, Timer } from "lucide-react";
import type { Counts, Item, ItemStatus, Project } from "@/mygo";
import { FADED_ICON, stageFaded } from "@/lib/project-sort";
import { elapsed, fullTime, isItemDue, useNow } from "@/lib/time";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { inQueueOrder, openProject, setBoardStatus, setItemStatus, showItemInProject, useAtlas } from "@/state/atlas";
import { ProjectIcon } from "./entity-icon";
import { IconButton } from "./icon-button";
import { TypeIcon } from "./item-marks";
import { Card, ProgressBody, total } from "./overview";
import { ScheduledChip, SnoozeMenu } from "./schedule-popover";

const STATUSES: ItemStatus[] = ["doing", "scheduled", "todo", "done"];

/** How many done items show at first, and how many more each click shows. */
const DONE_PAGE = 100;

/** A project with its items of the status picked, in their order, and how many there are, all shown or not. */
interface Group {
  project: Project;
  items: Item[];
  total: number;
}

function sumCounts(projects: Project[]): Counts {
  const c: Counts = { todo: 0, doing: 0, scheduled: 0, done: 0 };
  for (const p of projects) {
    c.todo += p.counts.todo;
    c.doing += p.counts.doing;
    c.scheduled += p.counts.scheduled;
    c.done += p.counts.done;
  }
  return c;
}

/**
 * 改进点: the ring and the counts of the items of the projects shown, the
 * counts' tiles picking a status; under them, the items of that status, by
 * project in the sidebar's order, the finished ones last, the projects set
 * aside or finished greyed. A click on an item opens its project's queue on
 * it; on a project, its queue. tag sits beside the title.
 */
export function BoardItems({ projects, tag }: { projects: Project[]; tag?: ReactNode }) {
  const all = useAtlas((s) => (s.activityOrg === s.orgId ? s.boardItems : null));
  const status = useAtlas((s) => s.boardStatus);
  const [limit, setLimit] = useState(DONE_PAGE);
  const now = useNow();

  const byId = useMemo(() => new Map((all ?? []).map((i) => [i.id, i])), [all]);
  const groups = useMemo(() => {
    const of = new Map<number, Item[]>();
    for (const it of all ?? []) {
      const list = of.get(it.projectId);
      if (list) list.push(it);
      else of.set(it.projectId, [it]);
    }
    const out: Record<ItemStatus, Group[]> = { doing: [], scheduled: [], todo: [], done: [] };
    for (const project of projects) {
      const items = of.get(project.id) ?? [];
      // Doing as they were started, scheduled soonest first, done latest first; to do in the queue's order.
      const todo = new Map(items.filter((i) => i.status === "todo").map((i) => [i.id, i]));
      const scheduled = items.filter((i) => i.status === "scheduled");
      scheduled.sort((a, b) => (a.scheduledAt || Infinity) - (b.scheduledAt || Infinity) || a.id - b.id);
      const lists: Record<ItemStatus, Item[]> = {
        doing: items.filter((i) => i.status === "doing"),
        scheduled,
        todo: inQueueOrder(items, todo.keys()).map((id) => todo.get(id)!),
        done: items.filter((i) => i.status === "done"),
      };
      for (const s of STATUSES) {
        const list = lists[s];
        if (list.length) out[s].push({ project, items: list, total: list.length });
      }
    }
    return out;
  }, [all, projects]);

  const dueCount = useMemo(
    () => groups.scheduled.reduce((n, g) => n + g.items.filter((i) => isItemDue(i, now)).length, 0),
    [groups.scheduled, now],
  );

  const count = (s: ItemStatus) => groups[s].reduce((n, g) => n + g.total, 0);
  const counts = sumCounts(projects);

  // Done ones show a page at a time, across the projects.
  let left = status === "done" ? limit : Infinity;
  const shown: Group[] = [];
  for (const g of groups[status]) {
    if (left <= 0) break;
    shown.push(g.items.length > left ? { ...g, items: g.items.slice(0, left) } : g);
    left -= g.items.length;
  }
  const more = status === "done" && count("done") > limit;

  return (
    <Card
      icon={<ListChecks />}
      title={
        <>
          改进点
          {tag}
        </>
      }
      aside={<span className="meta-mono whitespace-nowrap text-muted-foreground">共 {total(counts)} 条</span>}
    >
      <ProgressBody
        counts={counts}
        value={status}
        dueCount={dueCount}
        onPick={(s) => {
          setBoardStatus(s);
          setLimit(DONE_PAGE);
        }}
      />
      <div className={cn("flex flex-col gap-1 border-t border-foreground/[0.06] px-2 pt-2 pb-2", !all && "opacity-40")}>
        {all && shown.length === 0 && (
          <p className="px-2 py-6 text-center text-xs text-muted-foreground">
            {status === "doing"
              ? "没有进行中的改进点"
              : status === "scheduled"
                ? "没有定时的改进点"
                : status === "todo"
                  ? "没有待办的改进点"
                  : "还没有完成的改进点"}
          </p>
        )}
        {shown.map((g) => (
          <section key={g.project.id} className="flex flex-col">
            <button
              type="button"
              onClick={() => openProject(g.project.id)}
              className="group flex h-8 items-center gap-2 rounded-md px-2 text-left text-xs font-medium text-muted-foreground transition-colors hover:bg-accent/60 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
            >
              <ProjectIcon project={g.project} className={cn("size-3.5 shrink-0", stageFaded(g.project.stage) && `${FADED_ICON} transition-[opacity,filter] duration-150 group-hover:opacity-100 group-hover:grayscale-0`)} />
              <span className={cn("truncate", !stageFaded(g.project.stage) && "text-foreground")}>{g.project.name}</span>
              <span className="meta-mono rounded-full bg-foreground/[0.07] px-1.5 py-px font-normal">{g.total}</span>
              <ChevronRight className="size-3.5 shrink-0 opacity-0 transition-[opacity,translate] duration-150 group-hover:translate-x-0.5 group-hover:opacity-100" />
              <span className="ml-1 h-px flex-1 bg-foreground/[0.07]" />
            </button>
            {g.items.map((item) => (
              <ItemRow key={item.id} item={item} parent={byId.get(item.parentId)} now={now} />
            ))}
          </section>
        ))}
        {more && (
          <Button variant="ghost" size="sm" className="mt-1 self-center text-muted-foreground" onClick={() => setLimit(limit + DONE_PAGE)}>
            再显示 {Math.min(DONE_PAGE, count("done") - limit)} 条
          </Button>
        )}
      </div>
    </Card>
  );
}

/** An item: its kind, its parent's title faint before its own, and when it started, is scheduled, was noted or done. */
function ItemRow({ item, parent, now }: { item: Item; parent: Item | undefined; now: number }) {
  const due = isItemDue(item, now);
  const at = item.status === "doing" ? item.startedAt : item.status === "done" ? item.doneAt : item.createdAt;
  const span = elapsed(at, now);
  const label =
    item.status === "doing"
      ? span === "刚刚"
        ? "刚开始"
        : `已 ${span}`
      : span === "刚刚"
        ? item.status === "done"
          ? "刚完成"
          : "刚记下"
        : `${span}前${item.status === "done" ? "完成" : "记下"}`;
  return (
    <div
      className={cn(
        "signal-row group flex h-9 items-center gap-2 rounded-md pr-2 pl-7 transition-colors",
        due ? "bg-scheduled/[0.06] hover:bg-scheduled/[0.11]" : "hover:bg-accent/60",
      )}
    >
      <button
        type="button"
        onClick={() => void showItemInProject(item)}
        className="flex h-full min-w-0 flex-1 items-center gap-2.5 text-left focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
      >
        <TypeIcon type={item.type} />
        <span className="flex min-w-0 flex-1 items-baseline gap-1">
          {parent && <span className="max-w-[40%] shrink-0 truncate text-xs text-muted-foreground">{parent.title} ›</span>}
          <span className="min-w-0 truncate">{item.title}</span>
        </span>
      </button>
      {item.status === "scheduled" ? (
        <div className="flex shrink-0 items-center gap-1">
          <ScheduledChip item={item} now={now} />
          <div className="flex items-center opacity-0 transition-opacity duration-100 group-hover:opacity-100 focus-within:opacity-100">
            <IconButton label="开始进行" size="icon-xs" onClick={() => void setItemStatus(item.id, "doing")}>
              <Play />
            </IconButton>
            {due && (
              <SnoozeMenu itemId={item.id}>
                <IconButton label="稍后提醒" size="icon-xs">
                  <AlarmClock />
                </IconButton>
              </SnoozeMenu>
            )}
          </div>
        </div>
      ) : (
        at > 0 && (
          <span title={fullTime(at)} className="flex shrink-0 items-center justify-end gap-1 whitespace-nowrap">
            {item.status === "doing" && <Timer className="size-3 shrink-0 text-doing" />}
            <span className="meta-mono text-muted-foreground">{label}</span>
          </span>
        )
      )}
    </div>
  );
}
