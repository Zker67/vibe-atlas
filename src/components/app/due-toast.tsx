import { useEffect, useRef } from "react";
import { toast } from "sonner";
import { BellRing, Clock, Eye, Play, X } from "lucide-react";
import type { DueItem } from "@/mygo";
import { repeatLabel } from "@/lib/repeat";
import { Button } from "@/components/ui/button";
import {
  dismissAllDueAlerts,
  dismissDueAlert,
  openBoardScheduled,
  setItemStatus,
  showItemInProject,
  snoozeItem,
  useAtlas,
} from "@/state/atlas";

const BATCH_ID = "due-batch";
const MAX_SINGLE = 3;

/**
 * In-app reminder toasts at the bottom right when scheduled items arrive:
 * shows each item (up to 3) with quick actions to view, start, or snooze,
 * or one summary toast when more than 3 arrive together.
 */
export function DueToast() {
  const alerts = useAtlas((s) => s.dueAlerts);
  const shownRef = useRef<Set<string>>(new Set());

  useEffect(() => {
    const nextIds = new Set<string>();

    if (alerts.length > MAX_SINGLE) {
      nextIds.add(BATCH_ID);
      toast.custom(
        () => (
          <div className="flex w-80 flex-col gap-2 rounded-lg bg-popover p-3 text-popover-foreground shadow-lg ring-1 ring-foreground/10">
            <div className="flex items-start gap-2">
              <BellRing className="mt-0.5 size-4 shrink-0 text-scheduled" />
              <div className="min-w-0 flex-1">
                <div className="text-xs font-semibold">有 {alerts.length} 条定时改进点已到时间</div>
                <p className="mt-0.5 truncate text-xs text-muted-foreground">
                  「{alerts[0]!.item.title}」「{alerts[1]!.item.title}」等
                </p>
              </div>
              <button
                type="button"
                aria-label="忽略"
                onClick={dismissAllDueAlerts}
                className="rounded-sm p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                <X className="size-3.5" />
              </button>
            </div>
            <div className="flex items-center justify-end gap-1.5">
              <Button
                size="sm"
                className="h-7 px-2.5 text-xs"
                onClick={() => {
                  dismissAllDueAlerts();
                  openBoardScheduled();
                }}
              >
                <Eye className="size-3.5" />
                查看全部
              </Button>
            </div>
          </div>
        ),
        { id: BATCH_ID, duration: Infinity, onDismiss: dismissAllDueAlerts },
      );
    } else {
      for (const due of alerts) {
        const id = `due-${due.item.id}`;
        nextIds.add(id);
        toast.custom(() => <DueCard due={due} />, {
          id,
          duration: Infinity,
          onDismiss: () => dismissDueAlert(due.item.id),
        });
      }
    }

    for (const prev of shownRef.current) {
      if (!nextIds.has(prev)) toast.dismiss(prev);
    }
    shownRef.current = nextIds;
  }, [alerts]);

  return null;
}

function DueCard({ due }: { due: DueItem }) {
  const { item, projectName } = due;
  return (
    <div className="flex w-80 flex-col gap-2 rounded-lg bg-popover p-3 text-popover-foreground shadow-lg ring-1 ring-foreground/10">
      <div className="flex items-start gap-2">
        <BellRing className="mt-0.5 size-4 shrink-0 text-scheduled" />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
            <span className="truncate">{projectName}</span>
            <span>·</span>
            <span className="shrink-0 font-medium text-scheduled">已到点</span>
            {item.repeat && <span className="shrink-0">· {repeatLabel(item.repeat)}</span>}
          </div>
          <div className="mt-0.5 line-clamp-2 text-xs font-medium text-foreground">{item.title}</div>
        </div>
        <button
          type="button"
          aria-label="稍后处理"
          onClick={() => dismissDueAlert(item.id)}
          className="rounded-sm p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          <X className="size-3.5" />
        </button>
      </div>
      <div className="flex items-center gap-1.5">
        <Button
          variant="outline"
          size="sm"
          className="h-7 px-2 text-xs"
          onClick={() => {
            dismissDueAlert(item.id);
            void showItemInProject(item);
          }}
        >
          <Eye className="size-3" />
          查看
        </Button>
        <Button
          variant="ghost"
          size="sm"
          className="h-7 px-2 text-xs text-muted-foreground"
          onClick={() => void snoozeItem(item.id, Date.now() + 15 * 60_000)}
        >
          <Clock className="size-3" />
          +15分
        </Button>
        <Button
          variant="ghost"
          size="sm"
          className="h-7 px-2 text-xs text-muted-foreground"
          onClick={() => void snoozeItem(item.id, Date.now() + 60 * 60_000)}
        >
          +1时
        </Button>
        <Button
          size="sm"
          className="ml-auto h-7 px-2.5 text-xs"
          onClick={() => {
            dismissDueAlert(item.id);
            void setItemStatus(item.id, "doing");
          }}
        >
          <Play className="size-3" />
          开始
        </Button>
      </div>
    </div>
  );
}
