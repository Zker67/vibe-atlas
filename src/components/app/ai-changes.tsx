import { useCallback, useEffect, useMemo, useState } from "react";
import { Bot, ChevronRight, FolderKanban, History, TerminalSquare, Undo2, X } from "lucide-react";
import { Atlas, events, type AIChangeEntry, type Org, type Project, type UndoResult } from "@/mygo";
import { run } from "@/lib/api";
import { formatTime, fullTime, useNow } from "@/lib/time";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Scroller } from "@/components/ui/scroller";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useAtlas } from "@/state/atlas";
import { askConfirm, closeAiChanges, useDialogs, type AiChangesRequest } from "@/state/dialogs";
import { AgentIcon } from "./agent-icon";
import { Bullets } from "./bullets";
import { OrgIcon, ProjectIcon } from "./entity-icon";
import { aiClientName, aiTransport } from "./item-marks";
import { agentOf } from "./settings-ai";
import { toast } from "sonner";

/** The reasons of issues, each once, at most three; then how many in all, when more. */
function reasonList(issues: { reason: string }[]): string[] {
  const unique = [...new Set(issues.map((i) => i.reason))];
  return unique.length > 3 ? [...unique.slice(0, 3), `等 ${unique.length} 处`] : unique;
}

function reasons(issues: { reason: string }[]): string {
  const list = reasonList(issues);
  const more = list.length > 3 ? ` ${list.pop()!}` : "";
  return list.join("；") + more;
}

function report(res: UndoResult) {
  if (res.undone.length) toast.success(res.undone.length > 1 ? `已撤回 ${res.undone.length} 处改动` : "已撤回");
  if (res.skipped.length) toast.error(`${res.skipped.length} 处没能撤回：${reasons(res.skipped)}`);
}

/**
 * Undoes through call; when what it undoes was changed again since, asks
 * before putting it back over those changes.
 */
async function undo(call: (force: boolean) => Promise<UndoResult>) {
  const res = await run(call(false));
  if (!res) return;
  if (res.conflicts.length === 0) {
    report(res);
    return;
  }
  askConfirm({
    title: "AI 改过之后，这里又被改过",
    description: "仍然撤回，会用 AI 改之前的内容覆盖下面这些地方。",
    body: <Bullets items={reasonList(res.conflicts)} className="text-sm text-foreground" />,
    confirmText: "仍然撤回",
    destructive: true,
    onConfirm: async () => {
      const forced = await run(call(true));
      if (forced) report(forced);
    },
  });
}

function undoSession(group: Group) {
  askConfirm({
    title: "撤回这次会话的全部改动？",
    description: "将从最后一处开始，撤回这次会话的所有改动，包括当前筛选范围外的记录。",
    body: (
      <Bullets
        items={["改过的内容改回去", "新建的改进点移进回收站", "移进回收站的放回原处"]}
        className="text-sm text-foreground"
      />
    ),
    confirmText: "撤回",
    onConfirm: () => undo((force) => Atlas.undoAISession(group.session, force)),
  });
}

/** One conversation can span many CLI processes and interleave with another. */
interface Group {
  key: string;
  session: string;
  client: string | null;
  entries: AIChangeEntry[];
}

function groupsOf(list: AIChangeEntry[]): Group[] {
  const groups = new Map<string, Group>();
  for (const e of list) {
    // UndoAISession uses only the session. A named CLI group may include
    // commands with and without a recognizable client.
    const key = e.session || `entry/${e.id}`;
    const group = groups.get(key);
    if (group) {
      if (group.client !== e.client) group.client = null;
      group.entries.push(e);
    } else groups.set(key, { key, session: e.session, client: e.client, entries: [e] });
  }
  return [...groups.values()];
}

/** AI 改动记录: changes through CLI and MCP grouped by session. */
export function AiChangesDialog() {
  const request = useDialogs((s) => s.aiChanges);
  return (
    <Dialog open={!!request} onOpenChange={(open) => !open && closeAiChanges()}>
      <DialogContent className="flex h-[min(36rem,85vh)] flex-col gap-0 overflow-hidden p-0 sm:max-w-2xl">
        <DialogDescription className="sr-only">通过 CLI 或 MCP 做的改动，可以逐条或按会话撤回。</DialogDescription>
        {request && <AiChanges request={request} />}
      </DialogContent>
    </Dialog>
  );
}

const ALL = "all";

function AiChanges({ request }: { request: AiChangesRequest }) {
  const projects = useAtlas((s) => s.projects);
  const orgs = useAtlas((s) => s.orgs);
  const [target, setTarget] = useState(request.target ? request : null);
  const [project, setProject] = useState(ALL);
  const [list, setList] = useState<AIChangeEntry[] | null>(null);
  const now = useNow();

  const load = useCallback(() => {
    void Atlas.aiChanges({
      projectId: project === ALL ? 0 : Number(project),
      session: "",
      agentSession: "",
      target: target?.target ?? "",
      targetId: target?.targetId ?? 0,
      limit: 0,
    })
      .then(setList)
      .catch(() => setList([]));
  }, [project, target]);
  useEffect(() => {
    load();
    return events.changed.on(load);
  }, [load]);

  const projectOf = useMemo(() => new Map(projects.map((p) => [p.id, p])), [projects]);
  const orgOf = useMemo(() => new Map(orgs.map((o) => [o.id, o])), [orgs]);
  const groups = useMemo(() => groupsOf(list ?? []), [list]);

  return (
    <>
      <div className="flex h-12 shrink-0 items-center gap-2 border-b pr-12 pl-4">
        <History className="size-4 text-muted-foreground" />
        <DialogTitle className="text-sm font-semibold">AI 改动记录</DialogTitle>
        {target && (
          <span className="flex h-6 min-w-0 items-center gap-1 rounded-md bg-muted/70 pr-0.5 pl-2 text-xs animate-in fade-in-0">
            <span className="truncate">只看「{target.title}」</span>
            <button
              type="button"
              aria-label="看全部"
              className="grid size-5 place-items-center rounded-sm text-muted-foreground transition-colors hover:bg-foreground/10 hover:text-foreground"
              onClick={() => setTarget(null)}
            >
              <X className="size-3" />
            </button>
          </span>
        )}
        {!target && (
          <Select value={project} onValueChange={setProject}>
            <SelectTrigger size="sm" aria-label="按项目筛选" className="ml-auto max-w-48">
              <FolderKanban className="text-muted-foreground" />
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>全部项目</SelectItem>
              {projects.map((p) => (
                <SelectItem key={p.id} value={String(p.id)}>
                  <ProjectIcon project={p} className="size-3.5" />
                  {p.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      </div>
      {list && list.length === 0 ? (
        <Empty filtered={!!target || project !== ALL} />
      ) : (
        <Scroller className="flex-1" viewportClassName="px-2 pb-3">
          <div role="list" aria-label="AI 改动" className="flex flex-col">
            {groups.map((g) => (
              <section key={g.key} className="flex flex-col animate-in fade-in-0">
                <GroupHeader group={g} now={now} />
                {g.entries.map((e) => (
                  <ChangeRow key={e.id} entry={e} showClient={g.client === null} project={projectOf.get(e.projectId)} org={orgOf.get(e.orgId)} now={now} />
                ))}
              </section>
            ))}
          </div>
        </Scroller>
      )}
      <p className="shrink-0 border-t px-4 py-2 text-xs text-muted-foreground">保留 90 天。撤回后，新建的改进点进回收站，其他改动改回 AI 改之前的样子。</p>
    </>
  );
}

function GroupHeader({ group, now }: { group: Group; now: number }) {
  const first = group.entries.at(-1)!;
  const last = group.entries[0]!;
  const canUndoTogether = group.entries.some((e) => e.canUndoTogether);
  return (
    <div className="flex h-9 items-center gap-1.5 px-3 pt-3 pb-1 text-xs text-muted-foreground">
      {group.client === null || group.client === "vibe-atlas-cli/terminal" ? <TerminalSquare className="size-3.5" /> : <AgentIcon agent={agentOf(group.client)} />}
      <span className="font-medium text-foreground/80">
        {group.client === null ? "多个来源" : `${aiClientName(group.client)} · ${aiTransport(group.client)}`}
      </span>
      <span className="meta-mono">
        {formatTime(first.at, now)}
        {last.at - first.at > 60_000 && ` – ${formatTime(last.at, now).replace(/^(今天|昨天) /, "")}`}
      </span>
      <span>· {group.entries.length} 处</span>
      {canUndoTogether && (
        <Button variant="ghost" size="xs" className="ml-auto text-muted-foreground" onClick={() => undoSession(group)}>
          <Undo2 />
          撤回这次会话
        </Button>
      )}
    </div>
  );
}

/** Where a change was: its organization › its project, on a faint chip. */
function Where({ org, project, name }: { org: Org | undefined; project: Project | undefined; name: string }) {
  if (!project && !name) return null;
  return (
    <span className="flex h-5 min-w-0 items-center gap-1 rounded-md bg-foreground/[0.04] px-1.5 ring-1 ring-foreground/[0.06]">
      {org && (
        <>
          <OrgIcon org={org} className="size-3 opacity-80" />
          <span className="max-w-32 shrink-0 truncate">{org.name}</span>
          <ChevronRight aria-hidden className="size-3 shrink-0 opacity-50" />
        </>
      )}
      {project && <ProjectIcon project={project} className="size-3" />}
      <span className="truncate text-foreground/80">{project?.name ?? name}</span>
    </span>
  );
}

function ChangeRow({ entry, showClient, project, org, now }: { entry: AIChangeEntry; showClient: boolean; project: Project | undefined; org: Org | undefined; now: number }) {
  const undone = entry.undoneAt > 0;
  return (
    <div
      role="listitem"
      className="group flex min-h-12 items-center gap-3 rounded-md px-3 py-1.5 transition-colors duration-150 hover:bg-accent/50"
    >
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className={cn("truncate", undone && "text-muted-foreground line-through decoration-foreground/30")} title={entry.text}>
          {entry.text}
        </span>
        <div className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
          {showClient && <span className="shrink-0">{aiClientName(entry.client)} · {aiTransport(entry.client)}</span>}
          <Where org={org} project={project} name={entry.projectName} />
          {entry.gone && !undone && entry.action !== "trash_items" && <span className="shrink-0">· 已删除</span>}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <Tooltip>
          <TooltipTrigger asChild>
            <span className="meta-mono text-xs text-muted-foreground">{formatTime(entry.at, now)}</span>
          </TooltipTrigger>
          <TooltipContent>{fullTime(entry.at)}</TooltipContent>
        </Tooltip>
        {undone ? (
          <span className="w-16 text-right text-xs text-muted-foreground">已撤回</span>
        ) : (
          <Button
            variant="ghost"
            size="xs"
            className="w-16 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
            onClick={() => void undo((force) => Atlas.undoAIChange(entry.id, force))}
          >
            <Undo2 />
            撤回
          </Button>
        )}
      </div>
    </div>
  );
}

function Empty({ filtered }: { filtered: boolean }) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-3 p-8 text-center animate-in duration-300 fade-in-0">
      <span className="grid size-14 place-items-center rounded-2xl bg-muted text-muted-foreground ring-1 ring-foreground/[0.06]">
        <Bot className="size-6" />
      </span>
      <h2 className="text-base font-semibold">{filtered ? "这里没有 AI 改动" : "还没有 AI 改动"}</h2>
      <p className="max-w-72 text-sm text-muted-foreground">通过 CLI 或 MCP 做的每次改动都会记在这里，可以逐条或按会话撤回。</p>
    </div>
  );
}
