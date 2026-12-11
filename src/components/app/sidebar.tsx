import {
  Archive,
  ArrowRightLeft,
  ArrowUpDown,
  BellRing,
  BookOpen,
  Boxes,
  ChevronDown,
  ChevronRight,
  CornerDownRight,
  FolderKanban,
  Inbox,
  LayoutGrid,
  LayoutList,
  Plus,
  Settings,
  SquarePen,
  Trash2,
  Wrench,
  type LucideIcon,
} from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState, type ComponentProps, type ReactElement, type ReactNode, type RefObject } from "react";
import type { Module, Project } from "@/mygo";
import { cn } from "@/lib/utils";
import { run } from "@/lib/api";
import { isComposing } from "@/lib/keys";
import { Glide, useFlip } from "@/lib/motion";
import { stageInfo, UNSORTED } from "@/lib/labels";
import { DEFAULT_PROJECT_SORT, FADED_ICON, isChores, PROJECT_SORTS, stageFaded, type ProjectSort } from "@/lib/project-sort";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuTrigger,
} from "@/components/ui/context-menu";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Scroller } from "@/components/ui/scroller";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import {
  deleteModule,
  deleteProject,
  detectProjectIcon,
  moveModule,
  moveProject,
  moveProjectToOrg,
  openBoardScheduled,
  openProject,
  renameModule,
  renameProject,
  setModuleFilter,
  setModuleIcon,
  setProjectIcon,
  setView,
  useAtlas,
  useOrgProjects,
  type ModuleFilter,
} from "@/state/atlas";
import { askConfirm, askModule, askProject, openHelp, openSettings } from "@/state/dialogs";
import { setModulesOpen, setProjectSort, toggleFinished, useSidebar } from "@/state/sidebar";
import { ModuleIcon, OrgIcon, ProjectIcon, projectFallback } from "./entity-icon";
import { IconButton } from "./icon-button";
import { IconPopover } from "./icon-picker";
import { useModuleDropOver, useProjectDropOver } from "./queue";
import { SortableList, SortableRow } from "./sortable";
import { StageBadge, StageContextSub } from "./stage";

export function newProject() {
  askProject();
}

export function newModule() {
  askModule();
}

export function confirmDeleteProject(project: Project) {
  const total = project.counts.todo + project.counts.doing + project.counts.scheduled + project.counts.done;
  askConfirm({
    title: `删除项目「${project.name}」？`,
    description: total > 0 ? `它的模块和 ${total} 条改进点会一起删除，无法恢复。` : "它的模块会一起删除，无法恢复。",
    confirmText: "删除",
    destructive: true,
    onConfirm: () => deleteProject(project.id),
  });
}

export function Sidebar() {
  const collapsed = useSidebar((s) => s.collapsed);
  return (
    <aside
      data-collapsed={collapsed ? "" : undefined}
      className={cn(
        "app-frame flex shrink-0 flex-col overflow-hidden whitespace-nowrap text-sidebar-foreground transition-[width] duration-200 ease-out motion-reduce:transition-none",
        collapsed ? "w-14" : "w-60",
      )}
    >
      {/* The projects take the room the modules leave: the modules as tall as they need, at most a little over half. */}
      <div className="flex min-h-0 flex-1 flex-col">
        <Projects />
        <Modules />
      </div>
      <div className="flex shrink-0 flex-col gap-0.5 border-t p-2">
        <TrashButton />
        <FooterButton icon={BookOpen} label="使用说明" shortcut="F1" onClick={() => openHelp()} />
        <FooterButton icon={Settings} label="设置" shortcut="Ctrl+," onClick={() => openSettings()} />
      </div>
    </aside>
  );
}

/** In the rail of icons, what a row is, shown beside it as the pointer rests on it. */
function RailTip({ show, tip, children }: { show: boolean; tip: ReactNode; children: ReactElement }) {
  if (!show) return children;
  return (
    <Tooltip>
      <TooltipTrigger asChild>{children}</TooltipTrigger>
      <TooltipContent side="right">{tip}</TooltipContent>
    </Tooltip>
  );
}

/** A number beside a name in a tooltip. */
const tipMeta = (text: string | number) => <span className="meta-mono opacity-60">{text}</span>;

/** 回收站: opens the trash in the panel, or goes back to the queue; its icon bounces as items come in. */
function TrashButton() {
  const count = useAtlas((s) => s.trashCount);
  const active = useAtlas((s) => s.view === "trash");
  const collapsed = useSidebar((s) => s.collapsed);
  return (
    <RailTip show={collapsed} tip={<>回收站{count > 0 && tipMeta(count)}</>}>
      <button
        type="button"
        aria-pressed={active}
        aria-label={collapsed ? "回收站" : undefined}
        onClick={() => setView(active ? "queue" : "trash")}
        className={cn(
          "signal-row flex h-8 w-full items-center gap-2 rounded-md px-2 text-left transition-colors duration-150",
          collapsed && "justify-center px-0",
          active ? "bg-sidebar-accent font-medium text-sidebar-accent-foreground" : "text-muted-foreground hover:bg-sidebar-accent/60 hover:text-foreground",
        )}
      >
        <span className="relative flex shrink-0">
          <Trash2 key={count} className={cn("size-4 shrink-0", count > 0 && "animate-in duration-300 zoom-in-50")} />
          {collapsed && count > 0 && (
            <span className="meta-mono absolute -top-1.5 left-2.5 rounded-full bg-sidebar-accent px-1 text-[10px] leading-3.5 text-foreground">
              {count > 99 ? "99+" : count}
            </span>
          )}
        </span>
        {!collapsed && <span className="flex-1">回收站</span>}
        {!collapsed && count > 0 && <span className="meta-mono opacity-70">{count}</span>}
      </button>
    </RailTip>
  );
}

function FooterButton({ icon: Icon, label, shortcut, onClick }: { icon: LucideIcon; label: string; shortcut: string; onClick(): void }) {
  const collapsed = useSidebar((s) => s.collapsed);
  return (
    <RailTip show={collapsed} tip={<>{label}{tipMeta(shortcut)}</>}>
      <button
        type="button"
        aria-label={collapsed ? label : undefined}
        onClick={onClick}
        className={cn(
          "signal-row flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-muted-foreground transition-colors duration-150 hover:bg-sidebar-accent/60 hover:text-foreground",
          collapsed && "justify-center px-0",
        )}
      >
        <Icon className="size-4 shrink-0" />
        {!collapsed && <span className="flex-1">{label}</span>}
        {!collapsed && <span className="meta-mono opacity-70">{shortcut}</span>}
      </button>
    </RailTip>
  );
}

function SectionHeader({ title, onAdd, addLabel, tools }: { title: ReactNode; onAdd(): void; addLabel: string; tools?: ReactNode }) {
  const collapsed = useSidebar((s) => s.collapsed);
  return (
    <div
      className={cn(
        "flex h-8 shrink-0 items-center justify-between gap-2 px-3 pt-2 text-xs font-medium text-muted-foreground",
        collapsed && "justify-center px-0",
      )}
    >
      {!collapsed && <span className="flex min-w-0">{title}</span>}
      <span className="flex shrink-0 items-center gap-0.5">
        {!collapsed && tools}
        <IconButton label={addLabel} size="icon-xs" onClick={onAdd}>
          <Plus />
        </IconButton>
      </span>
    </div>
  );
}

interface RowProps {
  icon: LucideIcon;
  /** The row's own icon, drawn in place of icon with rowIcon's classes. */
  iconNode?: ReactNode;
  label: string;
  count?: number;
  active: boolean;
  onClick(): void;
  /** Shown before the count: the project has something doing. */
  doing?: boolean;
  /** How many scheduled items in this row are due now. */
  due?: number;
  /** In the rail, said after the name as the pointer rests on the row: a project's stage. */
  tipNote?: string;
  /** A project set aside or finished: its name greyed until pointed at or picked. */
  faded?: boolean;
  /** Names the row for useFlip, which slides it to where it moved. */
  flip?: string;
  onDoubleClick?(): void;
  /** Takes the label's place: the field that renames the row. */
  editor?: ReactNode;
  /** The module a row of the queue dropped here goes to, 0 for 未分类. */
  dropModule?: number;
  /** The project a row of the queue dropped here moves to. */
  dropProject?: number;
}

/** The fill under a list's row picked, sliding to the one picked now; hidden while rows are dragged. */
const SIDEBAR_GLIDE = { className: "bg-sidebar-accent in-[.dragging-rows]:invisible", selector: '[data-active="true"]' };

/** The classes of a row's icon. */
const rowIcon = (active: boolean) => cn("size-4 shrink-0", active ? "text-foreground" : "text-muted-foreground");

function Row({ icon: Icon, iconNode, label, count, active, onClick, doing, due = 0, tipNote, faded, flip, onDoubleClick, editor, dropModule, dropProject }: RowProps) {
  const collapsed = useSidebar((s) => s.collapsed);
  const Tag = editor ? "div" : "button";
  const moduleOver = useModuleDropOver(dropModule ?? -1);
  const projectOver = useProjectDropOver(dropProject ?? -1);
  const dropOver = moduleOver || projectOver;
  const icon = iconNode ?? <Icon className={rowIcon(active)} />;
  // The rail: the icon alone, its name and count beside it on hover; no
  // room for a field, so no renaming there.
  if (collapsed) {
    return (
      <RailTip
        show
        tip={
          <>
            {label}
            {tipNote && <span className="opacity-60">{tipNote}</span>}
            {due > 0 && <span className="text-scheduled">{due} 条已到点</span>}
            {count !== undefined && count > 0 && tipMeta(count)}
          </>
        }
      >
        <button
          type="button"
          aria-label={label}
          onClick={onClick}
          data-module-drop={dropModule}
          data-project-drop={dropProject}
          data-active={active}
          data-flip={flip}
          className={cn(
            "group/row signal-row relative flex h-8 w-full items-center justify-center rounded-md transition-colors duration-150",
            active ? "text-sidebar-accent-foreground in-[.dragging-rows]:bg-sidebar-accent" : "hover:bg-sidebar-accent/60",
            dropOver > 0 && "bg-primary/10 shadow-[inset_0_0_0_1.5px_var(--primary)] hover:bg-primary/10",
          )}
        >
          <span className="relative flex">
            {icon}
            {due > 0 ? (
              <span
                className="absolute -top-0.5 -right-1 size-2 rounded-full bg-scheduled ring-1 ring-sidebar"
                aria-label={`${due} 条定时已到点`}
              />
            ) : (
              doing && <span className="signal-dot absolute -top-0.5 -right-1 size-1.5 rounded-full" aria-label="有进行中的改进点" />
            )}
          </span>
        </button>
      </RailTip>
    );
  }
  return (
    <Tag
      type={editor ? undefined : "button"}
      onClick={editor ? undefined : onClick}
      onDoubleClick={onDoubleClick}
      data-module-drop={dropModule}
      data-project-drop={dropProject}
      data-active={active}
      data-flip={flip}
      className={cn(
        "group/row signal-row relative flex h-8 w-full items-center gap-2 rounded-md px-2 text-left transition-colors duration-150",
        // The list's Glide is its fill, but while rows are dragged, when the Glide hides.
        active ? "font-medium text-sidebar-accent-foreground in-[.dragging-rows]:bg-sidebar-accent" : "hover:bg-sidebar-accent/60",
        faded && !active && "text-muted-foreground hover:text-foreground",
        dropOver > 0 && "bg-primary/10 shadow-[inset_0_0_0_1.5px_var(--primary)] hover:bg-primary/10",
      )}
    >
      {icon}
      {editor ?? <span className="min-w-0 flex-1 truncate">{label}</span>}
      {due > 0 && (
        <span
          title={`${due} 条定时已到点`}
          aria-label={`${due} 条定时已到点`}
          className="signal-chip [--chip:var(--scheduled)] inline-flex h-4 shrink-0 items-center gap-0.5 rounded-full px-1 text-[10px] font-medium"
        >
          <BellRing className="size-2.5" />
          <span className="meta-mono">{due}</span>
        </span>
      )}
      {doing && <span className="signal-dot size-1.5 shrink-0 rounded-full" aria-label="有进行中的改进点" />}
      {dropOver > 0 ? (
        <span className="flex h-5 shrink-0 items-center gap-1 rounded-full bg-primary px-2 text-xs font-medium text-primary-foreground shadow-md animate-in fade-in-0 zoom-in-90 duration-150">
          <CornerDownRight className="size-3" />
          移入
          {dropOver > 1 && <span className="meta-mono opacity-80">· {dropOver} 条</span>}
        </span>
      ) : (
        count !== undefined && count > 0 && <span className="meta-mono text-muted-foreground">{count}</span>
      )}
    </Tag>
  );
}

/**
 * 全部项目 and the organization's chores (杂务) first, in a group of their
 * own above 项目, out of the list's scrolling and its order. Under 项目,
 * the projects in the order picked (by stage, by name, or the user's own; a
 * drag makes it the user's own), the finished ones in their own list at the
 * bottom under 已完结 N, folded away until opened; the project open shows
 * there even so. As a sorted order changes, the rows slide to their new
 * places.
 */
function Projects() {
  const all = useOrgProjects();
  const dueItems = useAtlas((s) => s.dueItems);
  const board = useAtlas((s) => s.view === "projects");
  // On 全部项目, its row is the one picked.
  const projectId = useAtlas((s) => (s.view === "projects" ? 0 : s.projectId));
  const openId = useAtlas((s) => s.projectId);
  const orgId = useAtlas((s) => s.orgId);
  const finishedOpen = useSidebar((s) => s.finishedOpen);
  const collapsed = useSidebar((s) => s.collapsed);
  const sort = useSidebar((s) => s.projectSort);
  const custom = sort === "custom";
  const viewport = useRef<HTMLDivElement>(null);
  useFlip(viewport, String(orgId));
  const chores = all.find(isChores);
  const projects = all.filter((p) => !isChores(p));
  const going = projects.filter((p) => p.stage !== "finished");
  const finished = projects.filter((p) => p.stage === "finished");
  const finishedShown = finishedOpen ? finished : finished.filter((p) => p.id === openId);
  const dueByProject = new Map<number, number>();
  let orgDue = 0;
  for (const d of dueItems) {
    dueByProject.set(d.item.projectId, (dueByProject.get(d.item.projectId) ?? 0) + 1);
    if (d.orgId === orgId) orgDue++;
  }
  return (
    <section className="flex min-h-0 flex-col">
      {/* Always in sight, whatever the list holds; useModulesFit counts it with the header. */}
      <div className="relative flex shrink-0 flex-col border-b px-2 pt-2 pb-1.5">
        <Glide {...SIDEBAR_GLIDE} />
        {projects.length > 0 && (
          <Row
            icon={LayoutGrid}
            label="全部项目"
            count={going.length}
            due={orgDue}
            active={board}
            onClick={() => (board ? setView("queue") : orgDue > 0 ? openBoardScheduled() : setView("projects"))}
          />
        )}
        {chores && <ChoresRow project={chores} active={chores.id === projectId} due={dueByProject.get(chores.id) ?? 0} />}
      </div>
      <SectionHeader title="项目" addLabel="新建项目" onAdd={newProject} tools={<ProjectSortMenu sort={sort} />} />
      <Scroller ref={viewport} viewportClassName="relative flex-initial px-2 pb-2">
        <Glide {...SIDEBAR_GLIDE} />
        {projects.length === 0 && !collapsed && (
          <button
            type="button"
            onClick={newProject}
            className="signal-row flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-muted-foreground transition-colors duration-150 hover:bg-sidebar-accent/60 hover:text-foreground"
          >
            <Plus className="size-4 shrink-0" />
            <span className="min-w-0 flex-1 truncate">还没有项目，新建一个</span>
          </button>
        )}
        <SortableList ids={going.map((p) => p.id)} onMove={(id, overId) => moveProject(id, overId)}>
          {going.map((p) => (
            <ProjectRow key={p.id} project={p} active={p.id === projectId} flip={!custom} due={dueByProject.get(p.id) ?? 0} />
          ))}
        </SortableList>
        {finished.length > 0 && <FinishedHeader count={finished.length} open={finishedOpen} />}
        <SortableList ids={finishedShown.map((p) => p.id)} onMove={(id, overId) => moveProject(id, overId)}>
          {finishedShown.map((p) => (
            <ProjectRow key={p.id} project={p} active={p.id === projectId} flip={!custom} due={dueByProject.get(p.id) ?? 0} />
          ))}
        </SortableList>
      </Scroller>
    </section>
  );
}

/** The button by 项目 that picks how the projects are ordered, lit while the order is not the default one. */
function ProjectSortMenu({ sort }: { sort: ProjectSort }) {
  const current = PROJECT_SORTS.find((s) => s.value === sort) ?? PROJECT_SORTS[0]!;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <IconButton
          label={`项目排序：${current.label}`}
          size="icon-xs"
          className={cn(sort !== DEFAULT_PROJECT_SORT && "text-primary hover:text-primary")}
        >
          <ArrowUpDown />
        </IconButton>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-48">
        <DropdownMenuLabel>项目排序</DropdownMenuLabel>
        <DropdownMenuRadioGroup value={sort} onValueChange={(v) => setProjectSort(v as ProjectSort)}>
          {PROJECT_SORTS.map((s) => (
            <DropdownMenuRadioItem key={s.value} value={s.value} className="items-start py-1.5">
              <s.icon className="mt-0.5" />
              <span className="flex min-w-0 flex-col gap-0.5">
                <span className="whitespace-nowrap">{s.label}</span>
                <span className="text-xs whitespace-nowrap text-muted-foreground">{s.hint}</span>
              </span>
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** 已完结 N, over the finished projects: a click shows them or folds them away. */
function FinishedHeader({ count, open }: { count: number; open: boolean }) {
  const collapsed = useSidebar((s) => s.collapsed);
  const label = open ? "收起已完结的项目" : "展开已完结的项目";
  return (
    <RailTip show={collapsed} tip={<>{label}{tipMeta(count)}</>}>
      <button
        type="button"
        aria-expanded={open}
        aria-label={collapsed ? label : undefined}
        onClick={toggleFinished}
        className={cn(
          "signal-row mt-1 flex h-7 w-full items-center gap-1.5 rounded-md px-2 text-left text-xs font-medium text-muted-foreground transition-colors duration-150 hover:bg-sidebar-accent/60 hover:text-foreground",
          collapsed && "justify-center px-0",
          collapsed && open && "text-foreground",
        )}
      >
        {collapsed ? (
          <Archive className="size-4 shrink-0" />
        ) : (
          <>
            <ChevronRight className={cn("size-3.5 shrink-0 transition-transform duration-150 motion-reduce:transition-none", open && "rotate-90")} />
            <span className="flex-1">已完结</span>
            <span className="meta-mono opacity-70">{count}</span>
          </>
        )}
      </button>
    </RailTip>
  );
}

/**
 * A project in the sidebar: dragged into another order, which becomes the
 * user's own, double-clicked to rename. Set aside or finished, it
 * greys out until pointed at. With flip, it slides to where the order
 * moves it.
 */
function ProjectRow({ project: p, active, flip, due }: { project: Project; active: boolean; flip: boolean; due: number }) {
  const [renaming, setRenaming] = useState(false);
  // In the rail a click on the icon opens the project; the picker is in 编辑项目.
  const collapsed = useSidebar((s) => s.collapsed);
  const orgs = useAtlas((s) => s.orgs);
  const otherOrgs = orgs.filter((o) => o.id !== p.orgId);
  const faded = stageFaded(p.stage);
  const iconClass = cn(
    rowIcon(active),
    faded && !active && `${FADED_ICON} transition-[opacity,filter] duration-150 group-hover/row:opacity-100 group-hover/row:grayscale-0`,
  );
  return (
    <SortableRow id={p.id}>
      <ContextMenu>
        <ContextMenuTrigger asChild>
          <div>
            <Row
              icon={FolderKanban}
              iconNode={
                <span className="relative flex shrink-0">
                  {collapsed ? <ProjectIcon project={p} className={iconClass} /> : <ProjectIconSpot project={p} className={iconClass} />}
                  <StageBadge project={p} tip={!collapsed} />
                </span>
              }
              label={p.name}
              count={p.counts.todo + p.counts.doing + p.counts.scheduled}
              doing={p.counts.doing > 0}
              due={due}
              tipNote={stageInfo(p.stage).label}
              faded={faded}
              flip={flip ? `project-${p.id}` : undefined}
              active={active}
              dropProject={p.id}
              onClick={() => openProject(p.id)}
              onDoubleClick={renaming ? undefined : () => setRenaming(true)}
              editor={
                renaming ? (
                  <NameInput
                    name={p.name}
                    label="项目名称"
                    maxLength={60}
                    onSave={(name) => renameProject(p.id, name)}
                    onDone={() => setRenaming(false)}
                  />
                ) : undefined
              }
            />
          </div>
        </ContextMenuTrigger>
        <ContextMenuContent>
          <ContextMenuItem onSelect={() => askProject(p)}>
            <SquarePen />
            编辑项目
          </ContextMenuItem>
          <StageContextSub project={p} />
          {otherOrgs.length > 0 && (
            <ContextMenuSub>
              <ContextMenuSubTrigger>
                <ArrowRightLeft />
                移到组织
              </ContextMenuSubTrigger>
              <ContextMenuSubContent className="max-h-80 w-48 overflow-y-auto">
                {otherOrgs.map((o) => (
                  <ContextMenuItem key={o.id} onSelect={() => void moveProjectToOrg(p.id, o.id)}>
                    <OrgIcon org={o} />
                    <span className="truncate">{o.name}</span>
                  </ContextMenuItem>
                ))}
              </ContextMenuSubContent>
            </ContextMenuSub>
          )}
          <ContextMenuSeparator />
          <ContextMenuItem variant="destructive" onSelect={() => confirmDeleteProject(p)}>
            <Trash2 />
            删除项目
          </ContextMenuItem>
        </ContextMenuContent>
      </ContextMenu>
    </SortableRow>
  );
}

/**
 * The organization's chores (杂务) in the sidebar: a project row in a fixed
 * place, not dragged, with no stage; double-clicked to rename. Its menu
 * only edits its name and icon: it cannot be deleted or moved.
 */
function ChoresRow({ project: p, active, due }: { project: Project; active: boolean; due: number }) {
  const [renaming, setRenaming] = useState(false);
  const collapsed = useSidebar((s) => s.collapsed);
  const iconClass = rowIcon(active);
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <div>
          <Row
            icon={Wrench}
            iconNode={collapsed ? <ProjectIcon project={p} className={iconClass} /> : <ProjectIconSpot project={p} className={iconClass} />}
            label={p.name}
            count={p.counts.todo + p.counts.doing + p.counts.scheduled}
            doing={p.counts.doing > 0}
            due={due}
            active={active}
            dropProject={p.id}
            onClick={() => openProject(p.id)}
            onDoubleClick={renaming ? undefined : () => setRenaming(true)}
            editor={
              renaming ? (
                <NameInput name={p.name} label="杂务名称" maxLength={60} onSave={(name) => renameProject(p.id, name)} onDone={() => setRenaming(false)} />
              ) : undefined
            }
          />
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>
        <ContextMenuItem onSelect={() => askProject(p)}>
          <SquarePen />
          编辑杂务
        </ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>
  );
}

/**
 * The icon of a row, which a click changes in a picker by it, as a double
 * click renames. The popover's trigger passes its props and ref through.
 */
function IconSpot({ open, className, onClick, ...props }: ComponentProps<"span"> & { open: boolean }) {
  return (
    <span
      role="button"
      tabIndex={-1}
      aria-label="更换图标"
      {...props}
      // The click opens the picker, not the row; a double click does not rename.
      onClick={(e) => {
        e.stopPropagation();
        onClick?.(e);
      }}
      onDoubleClick={(e) => e.stopPropagation()}
      className={cn(
        "-m-1 flex shrink-0 rounded-sm p-1 transition-[background-color,scale] duration-150 hover:scale-110 hover:bg-foreground/10",
        open && "bg-foreground/10",
        className,
      )}
    />
  );
}

function ProjectIconSpot({ project: p, className }: { project: Project; className: string }) {
  const [open, setOpen] = useState(false);
  return (
    <IconPopover
      open={open}
      onOpenChange={setOpen}
      side="right"
      value={p.icon}
      fallback={projectFallback(p)}
      onPick={async (icon) => {
        if (await setProjectIcon(p.id, icon)) setOpen(false);
      }}
      // The chores have no folder: their default icon, as a module's.
      auto={isChores(p) ? undefined : { detected: p.detectedIcon, hasFolder: !!p.folderPath, onDetect: async () => void (await detectProjectIcon(p.id)) }}
    >
      <IconSpot open={open}>
        <ProjectIcon project={p} className={className} />
      </IconSpot>
    </IconPopover>
  );
}

function ModuleIconSpot({ module: m, active }: { module: Module; active: boolean }) {
  const [open, setOpen] = useState(false);
  return (
    <IconPopover
      open={open}
      onOpenChange={setOpen}
      side="right"
      value={m.icon}
      fallback={Boxes}
      onPick={async (icon) => {
        if (await setModuleIcon(m.id, icon)) setOpen(false);
      }}
    >
      <IconSpot open={open}>
        <ModuleIcon module={m} className={rowIcon(active)} />
      </IconSpot>
    </IconPopover>
  );
}

function confirmDeleteModule(m: Module) {
  const total = m.counts.todo + m.counts.doing + m.counts.scheduled + m.counts.done;
  askConfirm({
    title: `删除模块「${m.name}」？`,
    description: total > 0 ? `下面的 ${total} 条改进点不会删除，会变成「${UNSORTED}」。` : undefined,
    confirmText: "删除",
    destructive: true,
    onConfirm: () => deleteModule(m.id),
  });
}

/** A sidebar row's height, for the rows of modules not yet shown. */
const ROW_HEIGHT = 32;

/**
 * Whether the projects above the modules section and the modules, open,
 * both fit the sidebar without the projects having to scroll. rows is how
 * many rows the open modules have; their height, once seen open, is kept.
 * key is the open project, none when 0.
 */
function useModulesFit(section: RefObject<HTMLElement | null>, rows: number, key: number): boolean {
  const [fits, setFits] = useState(true);
  const openHeight = useRef(0);
  useLayoutEffect(() => {
    const el = section.current;
    const box = el?.parentElement;
    const projects = el?.previousElementSibling;
    const list = projects?.querySelector<HTMLElement>(".scroller-viewport");
    if (!key || !el || !box || !projects || !list) return;
    // Another project, or other rows: seen open again before it counts.
    openHeight.current = 0;
    const measure = () => {
      // Open, the section has its list; folded and not yet seen open, its header and border, then the rows and the room under them.
      if (el.querySelector(".scroller-viewport")) openHeight.current = el.offsetHeight;
      const modules = openHeight.current || (el.firstElementChild?.clientHeight ?? 0) + 1 + rows * ROW_HEIGHT + 12;
      // Above the projects' list: the fixed rows and the header.
      let above = 0;
      for (const child of projects.children) if (child instanceof HTMLElement && !child.contains(list)) above += child.offsetHeight;
      setFits(above + list.scrollHeight + modules <= box.clientHeight + 1);
    };
    measure();
    const sizes = new ResizeObserver(measure);
    sizes.observe(box);
    sizes.observe(list);
    sizes.observe(el);
    for (const child of projects.children) sizes.observe(child);
    return () => sizes.disconnect();
  }, [section, rows, key]);
  return fits;
}

/**
 * The open project's modules, under the projects, as tall as they need and
 * at most a little over half the sidebar. They fold away under their
 * header, which then names the module picked. A project with modules has
 * them open; one with none (only 未分类) has them open while the sidebar
 * has room for them under the projects, and folded when it has not.
 * Opened or folded by hand, a project keeps it. The rail always lists them.
 */
function Modules() {
  const projectId = useAtlas((s) => s.projectId);
  const modules = useAtlas((s) => s.modules);
  const loaded = useAtlas((s) => s.modulesOf === s.projectId);
  const items = useAtlas((s) => s.items);
  const filter = useAtlas((s) => s.moduleFilter);
  const rail = useSidebar((s) => s.collapsed);
  const byHand = useSidebar((s) => s.modulesOpen[projectId]);
  const section = useRef<HTMLElement>(null);
  // Until the project's modules come, it stays as it was, not folding for a moment.
  const [was, setWas] = useState(true);
  const has = loaded ? modules.length > 0 : was;
  if (has !== was) setWas(has);

  const openItems = items.filter((i) => i.status !== "done");
  const unsortedTotal = items.filter((i) => i.moduleId === 0).length;
  const unsortedOpen = openItems.filter((i) => i.moduleId === 0).length;
  const fits = useModulesFit(section, 1 + modules.length + (unsortedTotal > 0 ? 1 : 0), projectId);
  if (!projectId) return null;

  const open = rail || (byHand ?? (has || fits));
  const toggle = () => setModulesOpen(projectId, !open);
  const pick = (f: ModuleFilter) => setModuleFilter(filter === f ? "all" : f);
  const picked = filter === "all" ? "" : filter === 0 ? UNSORTED : (modules.find((m) => m.id === filter)?.name ?? "");

  return (
    <section ref={section} className="flex max-h-[55%] shrink-0 flex-col border-t">
      <SectionHeader
        title={
          <button
            type="button"
            aria-expanded={open}
            onClick={toggle}
            className="-mx-1 flex min-w-0 items-center gap-1 rounded-sm px-1 transition-colors duration-150 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
          >
            模块
            {!open && picked && <span className="truncate font-normal text-foreground/80">· {picked}</span>}
          </button>
        }
        addLabel="新建模块"
        onAdd={newModule}
        tools={
          <IconButton label={open ? "收起模块" : "展开模块"} size="icon-xs" aria-expanded={open} onClick={toggle}>
            <ChevronDown className={cn("transition-transform duration-200 motion-reduce:transition-none", !open && "-rotate-90")} />
          </IconButton>
        }
      />
      {open ? (
        <Scroller
          className="animate-in fade-in-0 slide-in-from-top-1 duration-200 motion-reduce:animate-none"
          viewportClassName="relative flex-initial px-2 pb-3"
        >
          <Glide {...SIDEBAR_GLIDE} />
          <Row icon={LayoutList} label="全部" count={openItems.length} active={filter === "all"} onClick={() => setModuleFilter("all")} />
          <SortableList ids={modules.map((m) => m.id)} onMove={(id, overId) => moveModule(id, overId)}>
            {modules.map((m) => (
              <ModuleRow key={m.id} module={m} active={filter === m.id} onClick={() => pick(m.id)} />
            ))}
          </SortableList>
          {unsortedTotal > 0 && (
            <Row icon={Inbox} label={UNSORTED} count={unsortedOpen} active={filter === 0} onClick={() => pick(0)} dropModule={0} />
          )}
        </Scroller>
      ) : (
        <div className="h-1.5 shrink-0" />
      )}
    </section>
  );
}

/** A module in the sidebar: dragged into another order, double-clicked to rename. */
function ModuleRow({ module: m, active, onClick }: { module: Module; active: boolean; onClick(): void }) {
  const [renaming, setRenaming] = useState(false);
  const collapsed = useSidebar((s) => s.collapsed);
  return (
    <SortableRow id={m.id}>
      <ContextMenu>
        <ContextMenuTrigger asChild>
          <div>
            <Row
              icon={Boxes}
              iconNode={collapsed ? <ModuleIcon module={m} className={rowIcon(active)} /> : <ModuleIconSpot module={m} active={active} />}
              label={m.name}
              count={m.counts.todo + m.counts.doing + m.counts.scheduled}
              doing={m.counts.doing > 0}
              active={active}
              onClick={onClick}
              dropModule={m.id}
              onDoubleClick={
                renaming
                  ? undefined
                  : () => {
                      // The two clicks before toggled the filter off again: keep the module shown.
                      setModuleFilter(m.id);
                      setRenaming(true);
                    }
              }
              editor={
                renaming ? (
                  <NameInput
                    name={m.name}
                    label="模块名称"
                    maxLength={40}
                    onSave={(name) => renameModule(m.id, name)}
                    onDone={() => setRenaming(false)}
                  />
                ) : undefined
              }
            />
          </div>
        </ContextMenuTrigger>
        <ContextMenuContent>
          <ContextMenuItem onSelect={() => askModule(m)}>
            <SquarePen />
            编辑模块
          </ContextMenuItem>
          <ContextMenuSeparator />
          <ContextMenuItem variant="destructive" onSelect={() => confirmDeleteModule(m)}>
            <Trash2 />
            删除模块
          </ContextMenuItem>
        </ContextMenuContent>
      </ContextMenu>
    </SortableRow>
  );
}

interface NameInputProps {
  name: string;
  label: string;
  maxLength: number;
  onSave(name: string): Promise<unknown>;
  onDone(): void;
}

/** The field a name is edited in, in its row: Enter or leaving it saves, Esc cancels. */
function NameInput({ name: initial, label, maxLength, onSave, onDone }: NameInputProps) {
  const [draft, setDraft] = useState(initial);
  const field = useRef<HTMLInputElement>(null);
  const cancelled = useRef(false);
  useEffect(() => {
    field.current?.focus();
    field.current?.select();
  }, []);

  const finish = () => {
    const name = draft.trim();
    if (!cancelled.current && name && name !== initial) void run(onSave(name));
    onDone();
  };

  return (
    <input
      ref={field}
      value={draft}
      maxLength={maxLength}
      aria-label={label}
      spellCheck={false}
      className="-mx-1 h-6 min-w-0 flex-1 rounded-sm bg-background px-1 font-normal ring-1 ring-ring/50 outline-none"
      onChange={(e) => setDraft(e.target.value)}
      // Selecting text in the field must not drag the row.
      onPointerDown={(e) => e.stopPropagation()}
      onBlur={finish}
      onKeyDown={(e) => {
        if (isComposing(e)) return;
        if (e.key === "Enter") {
          e.preventDefault();
          e.currentTarget.blur();
        } else if (e.key === "Escape") {
          e.preventDefault();
          cancelled.current = true;
          e.currentTarget.blur();
        }
      }}
    />
  );
}
