import { BellRing, Bot } from "lucide-react";
import type { AIChange, Item, ItemType } from "@/mygo";
import { cn } from "@/lib/utils";
import { statusInfo, typeInfo } from "@/lib/labels";
import { formatTime, fullTime, isItemDue, useNow } from "@/lib/time";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

/** The icon of an item's kind, in its color. */
export function TypeIcon({ type, className }: { type: ItemType; className?: string }) {
  const info = typeInfo(type);
  const Icon = info.icon;
  return <Icon aria-label={info.label} className={cn("size-3.5 shrink-0", info.text, className)} />;
}

/** An item's kind as a small colored chip. */
export function TypeChip({ type, className }: { type: ItemType; className?: string }) {
  const info = typeInfo(type);
  const Icon = info.icon;
  return (
    <span className={cn("signal-chip inline-flex h-5 shrink-0 items-center gap-1 rounded-md px-1.5 text-xs font-medium", info.chip, className)}>
      <Icon className="size-3" />
      {info.label}
    </span>
  );
}

/** The circle at the start of a row: a click marks the item done, or reopens it. */
export function StatusButton({ item, onToggle }: { item: Item; onToggle(): void }) {
  const now = useNow();
  const info = statusInfo(item.status);
  const due = isItemDue(item, now);
  const Icon = due ? BellRing : info.icon;
  const label = item.status === "done" ? "重新打开" : "标为完成";
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          aria-label={label}
          onClick={(e) => {
            e.stopPropagation();
            onToggle();
          }}
          onPointerDown={(e) => e.stopPropagation()}
          className={cn(
            "grid size-5 shrink-0 place-items-center rounded-full transition-transform duration-150 hover:scale-110 focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none",
            info.text,
            item.status === "todo" && "hover:text-done",
          )}
        >
          <Icon className={cn("size-4", (item.status === "doing" || due) && "animate-pulse")} />
        </button>
      </TooltipTrigger>
      <TooltipContent>
        {label}
        <span className="ml-1.5 opacity-60">D</span>
      </TooltipContent>
    </Tooltip>
  );
}

/** The name an AI app gave itself, as people write it. */
export function aiClientName(client: string): string {
  const c = client.toLowerCase();
  if (c === "vibe-atlas-cli/terminal") return "终端";
  if (c.includes("claude")) return "Claude Code";
  if (c.includes("codex")) return "Codex";
  if (c.includes("gemini")) return "Gemini";
  if (c.includes("codeg")) return "codeg";
  return client || "AI";
}

export function aiTransport(client: string): "CLI" | "MCP" {
  return client.startsWith("vibe-atlas-cli/") ? "CLI" : "MCP";
}

/** What an AI app did with each MCP tool. */
const AI_ACTIONS: Record<string, string> = {
  create_items: "新建",
  update_item: "修改",
  set_item_status: "改了状态",
  update_project: "修改",
  move_items: "移动",
  link_items: "改了前置",
  trash_items: "删除",
};

/** What an AI change says: Claude Code 通过 MCP 修改 · 今天 14:05. */
export function aiChangeText(change: AIChange, now = Date.now()): string {
  return `${aiClientName(change.client)} 通过 ${aiTransport(change.client)} ${AI_ACTIONS[change.action] ?? "修改"} · ${formatTime(change.at, now)}`;
}

/**
 * Marks what an AI app changed last, through MCP; who and when show under
 * the pointer. With onOpen, it is a button that opens AI 改动记录.
 */
export function AiChangeMark({ change, label, className, onOpen }: { change: AIChange; label?: boolean; className?: string; onOpen?(): void }) {
  const now = useNow();
  const Tag = onOpen ? "button" : "span";
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Tag
          type={onOpen ? "button" : undefined}
          onClick={onOpen}
          aria-label={aiChangeText(change, now)}
          className={cn(
            "inline-flex shrink-0 items-center gap-1 text-muted-foreground",
            onOpen && "rounded-sm transition-colors hover:text-foreground",
            className,
          )}
        >
          <Bot className="size-3.5" />
          {label && <span className="text-xs">AI 改过</span>}
        </Tag>
      </TooltipTrigger>
      <TooltipContent>
        {aiChangeText(change, now)}
        <span className="meta-mono ml-1.5 opacity-60">{fullTime(change.at)}</span>
        {onOpen && <span className="ml-1.5 opacity-60">· 点击查看记录</span>}
      </TooltipContent>
    </Tooltip>
  );
}
