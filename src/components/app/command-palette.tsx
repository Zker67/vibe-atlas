import { useDeferredValue, useEffect, useMemo, useState, type ReactNode } from "react";
import { Command as CommandPrimitive } from "cmdk";
import {
  BookOpen,
  Bot,
  Boxes,
  Building2,
  ChartPie,
  Database,
  FolderOpen,
  FolderPlus,
  History,
  LayoutGrid,
  ListPlus,
  ListTodo,
  Monitor,
  Moon,
  PanelLeft,
  Palette,
  RefreshCw,
  Search,
  Settings,
  SlidersHorizontal,
  SquarePen,
  Sun,
  Trash2,
  Workflow,
  type LucideIcon,
} from "lucide-react";
import { Atlas, type Item, type NoteHit, type Org, type Project, type Theme } from "@/mygo";
import { run } from "@/lib/api";
import { isComposing } from "@/lib/keys";
import { stageInfo, statusInfo } from "@/lib/labels";
import { FADED_ICON, isChores, stageFaded } from "@/lib/project-sort";
import { marksOf, matchText, parseQuery, pieces, type Hit, type Query } from "@/lib/search";
import { cn } from "@/lib/utils";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Kbd } from "@/components/ui/kbd";
import {
  focusNewItem,
  openProject,
  openProjectFolder,
  recentProjects,
  setView,
  showItemInProject,
  switchOrg,
  useAtlas,
} from "@/state/atlas";
import {
  askModule,
  askOrg,
  askProject,
  closePalette,
  openAiChanges,
  openHelp,
  openSettings,
  showSettingsTab,
  useDialogs,
  type SettingsTab,
} from "@/state/dialogs";
import { toggleSidebar, useSidebar } from "@/state/sidebar";
import { checkForUpdates } from "@/state/updates";
import { OrgIcon, ProjectIcon } from "./entity-icon";
import { TypeIcon } from "./item-marks";

/** How many of each kind the palette lists at most. */
const LIMITS = { command: 8, org: 5, project: 8, item: 20, note: 10 } as const;

/** How long typing stops before the notes are searched. */
const NOTES_DELAY = 150;

/** Something the palette does: its name, other words it is found by, its icon and shortcut. */
interface Command {
  id: string;
  label: string;
  keywords?: string;
  icon: LucideIcon;
  shortcut?: string;
  run(): void;
}

const SETTINGS_TABS: { tab: SettingsTab; label: string; icon: LucideIcon }[] = [
  { tab: "general", label: "常规", icon: SlidersHorizontal },
  { tab: "appearance", label: "外观", icon: Palette },
  { tab: "items", label: "改进点", icon: ListTodo },
  { tab: "ai", label: "AI 接入", icon: Bot },
  { tab: "data", label: "数据", icon: Database },
  { tab: "updates", label: "更新", icon: RefreshCw },
];

const THEMES: { value: Theme; label: string; icon: LucideIcon }[] = [
  { value: "system", label: "跟随系统", icon: Monitor },
  { value: "light", label: "浅色", icon: Sun },
  { value: "dark", label: "深色", icon: Moon },
];

function setTheme(theme: Theme) {
  void run(Atlas.setTheme(theme)).then((s) => s && useAtlas.setState({ settings: s }));
}

/** What can be done now, the open project's own only while one is open. */
function useCommands(): Command[] {
  const project = useAtlas((s) => s.projects.find((p) => p.id === s.projectId));
  const collapsed = useSidebar((s) => s.collapsed);
  return useMemo(() => {
    const out: Command[] = [];
    if (project) {
      out.push(
        { id: "new-item", label: "新建改进点", keywords: "记录 添加", icon: ListPlus, shortcut: "N", run: focusNewItem },
        { id: "queue", label: "队列", keywords: "列表", icon: ListTodo, run: () => setView("queue") },
        { id: "flow", label: "流程图", keywords: "前置 依赖", icon: Workflow, run: () => setView("flow") },
        { id: "overview", label: "总览", keywords: "进度 统计", icon: ChartPie, run: () => setView("overview") },
      );
    }
    out.push(
      { id: "projects", label: "全部项目", keywords: "看板 阶段", icon: LayoutGrid, run: () => setView("projects") },
      { id: "trash", label: "回收站", keywords: "删除 恢复", icon: Trash2, run: () => setView("trash") },
      { id: "ai-changes", label: "AI 改动记录", keywords: "MCP CLI Skill 撤回 Claude Codex", icon: History, run: () => openAiChanges() },
      { id: "new-project", label: "新建项目", icon: FolderPlus, run: () => askProject() },
    );
    if (project) {
      out.push(
        { id: "new-module", label: "新建模块", icon: Boxes, run: () => askModule() },
        {
          id: "edit-project",
          label: isChores(project) ? `编辑杂务「${project.name}」` : `编辑项目「${project.name}」`,
          keywords: isChores(project) ? "改名 图标" : "改名 图标 文件夹",
          icon: SquarePen,
          run: () => askProject(project),
        },
      );
      if (project.folderPath && project.folderExists) {
        out.push({ id: "open-folder", label: "打开项目文件夹", icon: FolderOpen, run: () => openProjectFolder(project.id) });
      }
    }
    out.push(
      { id: "new-org", label: "新建组织", icon: Building2, run: () => askOrg() },
      { id: "settings", label: "设置", icon: Settings, shortcut: "Ctrl+,", run: () => openSettings() },
      ...SETTINGS_TABS.map(
        (t): Command => ({
          id: `settings-${t.tab}`,
          label: `设置：${t.label}`,
          keywords: t.tab === "ai" ? "CLI Skill MCP Codex Claude" : undefined,
          icon: t.icon,
          run: () => showSettingsTab(t.tab),
        }),
      ),
      { id: "help", label: "使用说明", keywords: "帮助 快捷键", icon: BookOpen, shortcut: "F1", run: () => openHelp() },
      ...THEMES.map(
        (t): Command => ({ id: `theme-${t.value}`, label: `外观：${t.label}`, keywords: "主题 颜色", icon: t.icon, run: () => setTheme(t.value) }),
      ),
      { id: "sidebar", label: collapsed ? "展开侧栏" : "收起侧栏", keywords: "窄栏", icon: PanelLeft, shortcut: "Ctrl+\\", run: toggleSidebar },
      {
        id: "check-updates",
        label: "检查更新",
        keywords: "版本 升级",
        icon: RefreshCw,
        run: () => {
          showSettingsTab("updates");
          void checkForUpdates();
        },
      },
    );
    return out;
  }, [project, collapsed]);
}

/** A row of the results: its key in the list, how well it matched, and what it is. */
type Row =
  | { key: string; hit: Hit; kind: "command"; command: Command }
  | { key: string; hit: Hit; kind: "org"; org: Org }
  | { key: string; hit: Hit; kind: "project"; project: Project }
  | { key: string; hit: Hit; kind: "item"; item: Item; note?: string };

interface Group {
  heading: string;
  rows: Row[];
}

/** The best matches of list, at most limit of them, ties kept in the list's order. */
function best<T>(list: T[], hit: (t: T) => Hit | null, limit: number): { t: T; hit: Hit }[] {
  const out: { t: T; hit: Hit; at: number }[] = [];
  list.forEach((t, at) => {
    const h = hit(t);
    if (h) out.push({ t, hit: h, at });
  });
  out.sort((a, b) => b.hit.score - a.hit.score || a.at - b.at);
  return out.slice(0, limit);
}

const STATUS_RANK = { doing: 0, scheduled: 1, todo: 2, done: 3 } as const;

/** The groups of results of a query: by the kinds it looks in, the best match's group first. */
function results(
  query: Query,
  data: { commands: Command[]; orgs: Org[]; projects: Project[]; items: Item[]; notes: NoteHit[]; orgId: number },
): Group[] {
  const { scope, words } = query;
  const empty = !words.length;
  const groups: (Group & { top: number; order: number })[] = [];
  const add = (heading: string, rows: Row[], order: number) => {
    if (rows.length) groups.push({ heading, rows, top: Math.max(...rows.map((r) => r.hit.score)), order });
  };
  const none: Hit = { score: 0, marks: [] };

  if (!scope && empty) {
    // Nothing typed: the projects opened lately, then what can be done.
    const byId = new Map(data.projects.map((p) => [p.id, p]));
    const recent = recentProjects()
      .map((id) => byId.get(id))
      .filter((p): p is Project => !!p)
      .slice(0, 5);
    add("最近打开", recent.map((project) => ({ key: `project:${project.id}`, hit: none, kind: "project", project })), 0);
    add("功能", data.commands.map((command) => ({ key: `command:${command.id}`, hit: none, kind: "command", command })), 1);
    return groups;
  }

  if (!scope || scope === "command") {
    const found = best(
      data.commands,
      (c) => matchText(c.label, words) ?? (c.keywords && matchText(c.keywords, words) ? { score: 10, marks: [] } : null),
      empty ? data.commands.length : LIMITS.command,
    );
    add("功能", found.map(({ t, hit }) => ({ key: `command:${t.id}`, hit, kind: "command", command: t })), 2);
  }
  if (!scope || scope === "project") {
    // Not finished, and of the organization open, come first among equals.
    const ordered = [...data.projects];
    ordered.sort(
      (a, b) => Number(a.stage === "finished") - Number(b.stage === "finished") || Number(a.orgId !== data.orgId) - Number(b.orgId !== data.orgId),
    );
    const found = best(ordered, (p) => matchText(p.name, words), empty ? ordered.length : LIMITS.project);
    add("项目", found.map(({ t, hit }) => ({ key: `project:${t.id}`, hit, kind: "project", project: t })), 0);
  }
  if (!scope || scope === "org") {
    const found = best(data.orgs, (o) => matchText(o.name, words), empty ? data.orgs.length : LIMITS.org);
    add("组织", found.map(({ t, hit }) => ({ key: `org:${t.id}`, hit, kind: "org", org: t })), 3);
  }
  if (!scope && !empty) {
    const ordered = [...data.items];
    ordered.sort((a, b) => STATUS_RANK[a.status] - STATUS_RANK[b.status] || b.updatedAt - a.updatedAt);
    const found = best(ordered, (i) => matchText(i.title, words), LIMITS.item);
    const rows: Row[] = found.map(({ t, hit }) => ({ key: `item:${t.id}`, hit, kind: "item", item: t }));
    // Then the ones found by their notes alone.
    const shown = new Set(found.map((f) => f.t.id));
    const byId = new Map(data.items.map((i) => [i.id, i]));
    for (const n of data.notes) {
      const item = byId.get(n.itemId);
      if (!item || shown.has(item.id) || rows.length >= LIMITS.item + LIMITS.note) continue;
      shown.add(item.id);
      rows.push({ key: `item:${item.id}`, hit: { score: 15, marks: [] }, kind: "item", item, note: n.snippet });
    }
    add("改进点", rows, 1);
  }
  groups.sort((a, b) => b.top - a.top || a.order - b.order);
  return groups;
}

/** Does what a row stands for, once the palette has closed. */
function act(row: Row) {
  closePalette();
  requestAnimationFrame(() => {
    switch (row.kind) {
      case "command":
        row.command.run();
        return;
      case "org":
        switchOrg(row.org.id);
        return;
      case "project":
        openProject(row.project.id);
        setView("queue");
        return;
      case "item":
        void showItemInProject(row.item);
    }
  });
}

/** Ctrl+K: search every organization, project and item, and what can be done; Enter opens or does it. */
export default function CommandPalette() {
  const open = useDialogs((s) => s.palette);
  return (
    <Dialog open={open} onOpenChange={(o) => !o && closePalette()}>
      <DialogContent
        showCloseButton={false}
        className="top-[12vh] flex max-h-[min(34rem,76vh)] translate-y-0 flex-col gap-0 overflow-hidden p-0 sm:max-w-xl"
        onEscapeKeyDown={(e) => {
          // The Escape that cancels a Chinese candidate leaves the palette open.
          if (isComposing(e)) e.preventDefault();
        }}
        // What was done takes the keyboard where it goes, not back to the button.
        onCloseAutoFocus={(e) => e.preventDefault()}
        // A dialog closing as the palette opens hands the focus back behind it: that does not close the palette.
        onFocusOutside={(e) => e.preventDefault()}
      >
        <DialogTitle className="sr-only">搜索或跳转</DialogTitle>
        <DialogDescription className="sr-only">搜索组织、项目、改进点和功能</DialogDescription>
        {open && <PaletteBody />}
      </DialogContent>
    </Dialog>
  );
}

function PaletteBody() {
  const [text, setText] = useState("");
  const typed = useDeferredValue(text);
  const query = useMemo(() => parseQuery(typed), [typed]);
  const commands = useCommands();
  const orgs = useAtlas((s) => s.orgs);
  const projects = useAtlas((s) => s.projects);
  const orgId = useAtlas((s) => s.orgId);
  const [items, setItems] = useState<Item[]>([]);
  const [notes, setNotes] = useState<{ for: string; hits: NoteHit[] }>({ for: "", hits: [] });

  // Every item, without notes, once each time the palette opens.
  useEffect(() => {
    let live = true;
    void run(Atlas.allItems()).then((list) => live && list && setItems(list));
    return () => {
      live = false;
    };
  }, []);

  // The notes, once typing stops for a moment.
  const noteQuery = query.scope ? "" : query.words.join(" ");
  useEffect(() => {
    if (!noteQuery) return;
    let live = true;
    const timer = window.setTimeout(() => {
      void run(Atlas.searchNotes(noteQuery)).then((hits) => live && hits && setNotes({ for: noteQuery, hits }));
    }, NOTES_DELAY);
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [noteQuery]);

  const groups = useMemo(
    () => results(query, { commands, orgs, projects, items, notes: notes.for === noteQuery ? notes.hits : [], orgId }),
    [query, commands, orgs, projects, items, notes, noteQuery, orgId],
  );
  const orgName = useMemo(() => new Map(orgs.map((o) => [o.id, o.name])), [orgs]);
  const projectOf = useMemo(() => new Map(projects.map((p) => [p.id, p])), [projects]);

  // The first row is picked as the results change; the arrows move from there.
  const first = groups[0]?.rows[0]?.key ?? "";
  const [picked, setPicked] = useState(first);
  const [was, setWas] = useState(first);
  if (first !== was) {
    setWas(first);
    setPicked(first);
  }

  return (
    <CommandPrimitive shouldFilter={false} loop vimBindings={false} value={picked} onValueChange={setPicked} label="搜索结果" className="flex min-h-0 flex-col">
      <div className="flex h-12 shrink-0 items-center gap-2.5 border-b px-4">
        <Search className="size-4 shrink-0 text-muted-foreground" />
        <CommandPrimitive.Input
          value={text}
          onValueChange={setText}
          placeholder="搜索项目、改进点、组织或功能…"
          className="h-full min-w-0 flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
        />
        <Kbd>Esc</Kbd>
      </div>
      <CommandPrimitive.List className="min-h-0 flex-1 scroll-py-1 overflow-y-auto p-1.5">
        {groups.length === 0 && (
          <div className="flex flex-col items-center gap-1 px-4 py-10 text-center text-sm text-muted-foreground">
            <Search className="mb-1 size-5 opacity-50" />
            没有找到「{text.trim()}」
            <span className="text-xs">试试拼音、首字母，或用 &gt; 只搜功能、# 只搜项目、@ 只搜组织</span>
          </div>
        )}
        {groups.map((g) => (
          <CommandPrimitive.Group
            key={g.heading}
            heading={g.heading}
            className="[&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pt-2 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:text-xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:text-muted-foreground"
          >
            {g.rows.map((row) => (
              <CommandPrimitive.Item
                key={row.key}
                value={row.key}
                onSelect={() => act(row)}
                className="flex min-h-9 cursor-default items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm select-none data-[selected=true]:bg-accent data-[selected=true]:text-accent-foreground"
              >
                <RowBody row={row} words={query.words} orgName={orgName} projectOf={projectOf} orgId={orgId} />
              </CommandPrimitive.Item>
            ))}
          </CommandPrimitive.Group>
        ))}
      </CommandPrimitive.List>
      <div className="flex h-9 shrink-0 items-center gap-3 border-t px-4 text-xs text-muted-foreground">
        <span className="flex items-center gap-1">
          <Kbd>↑</Kbd>
          <Kbd>↓</Kbd>
          选择
        </span>
        <span className="flex items-center gap-1">
          <Kbd>Enter</Kbd>
          打开
        </span>
        <span className="ml-auto flex items-center gap-1">
          <Kbd>&gt;</Kbd>功能
          <Kbd className="ml-1">#</Kbd>项目
          <Kbd className="ml-1">@</Kbd>组织
        </span>
      </div>
    </CommandPrimitive>
  );
}

/** A text with the characters marked lit. */
function Lit({ text, marks, className }: { text: string; marks: readonly number[]; className?: string }) {
  return (
    <span className={cn("truncate", className)}>
      {pieces(text, marks).map((p, i) =>
        p.lit ? (
          <mark key={i} className="rounded-[2px] bg-transparent font-semibold text-primary">
            {p.text}
          </mark>
        ) : (
          p.text
        ),
      )}
    </span>
  );
}

function Aside({ children }: { children: ReactNode }) {
  return <span className="ml-auto flex max-w-[45%] shrink-0 items-center gap-1.5 pl-2 text-xs text-muted-foreground">{children}</span>;
}

function RowBody({
  row,
  words,
  orgName,
  projectOf,
  orgId,
}: {
  row: Row;
  words: string[];
  orgName: Map<number, string>;
  projectOf: Map<number, Project>;
  orgId: number;
}) {
  switch (row.kind) {
    case "command": {
      const c = row.command;
      return (
        <>
          <c.icon className="size-4 shrink-0 text-muted-foreground" />
          <Lit text={c.label} marks={row.hit.marks} />
          {c.shortcut && (
            <Aside>
              <Kbd>{c.shortcut}</Kbd>
            </Aside>
          )}
        </>
      );
    }
    case "org": {
      const o = row.org;
      return (
        <>
          <OrgIcon org={o} className="size-4 shrink-0" />
          <Lit text={o.name} marks={row.hit.marks} />
          <Aside>{o.id === orgId ? "当前组织" : "切换到这个组织"}</Aside>
        </>
      );
    }
    case "project": {
      const p = row.project;
      const stage = stageInfo(p.stage);
      const faded = stageFaded(p.stage);
      return (
        <>
          <ProjectIcon project={p} className={cn("size-4 shrink-0", faded && FADED_ICON)} />
          <Lit text={p.name} marks={row.hit.marks} className={cn(faded && "text-muted-foreground")} />
          <Aside>
            {p.orgId !== orgId && <span className="truncate">{orgName.get(p.orgId)}</span>}
            {/* The chores have no stage. */}
            {isChores(p) ? (
              <span className="shrink-0">杂务</span>
            ) : (
              <span className={cn("signal-chip inline-flex h-5 shrink-0 items-center gap-1 rounded-full px-1.5 font-medium", stage.chip)}>
                <stage.icon className="size-3" />
                {stage.label}
              </span>
            )}
          </Aside>
        </>
      );
    }
    case "item": {
      const it = row.item;
      const status = statusInfo(it.status);
      const project = projectOf.get(it.projectId);
      const where = project ? (project.orgId === orgId ? project.name : `${orgName.get(project.orgId) ?? ""} › ${project.name}`) : "";
      return (
        <>
          <status.icon className={cn("size-4 shrink-0", status.text)} />
          <TypeIcon type={it.type} className="shrink-0" />
          <span className="flex min-w-0 flex-col">
            <Lit text={it.title} marks={row.hit.marks} className={cn(it.status === "done" && "text-muted-foreground")} />
            {row.note && <Lit text={row.note} marks={marksOf(row.note, words)} className="text-xs text-muted-foreground" />}
          </span>
          <Aside>
            <span className="truncate">{where}</span>
          </Aside>
        </>
      );
    }
  }
}
