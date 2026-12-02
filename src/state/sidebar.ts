import { create } from "zustand";
import { readProjectSort, saveProjectSort, type ProjectSort } from "@/lib/project-sort";

// Whether the sidebar is folded into a rail of icons, whether its
// finished projects are shown, how the projects are ordered, and which
// projects' modules were opened or folded by hand, all kept on this machine.

const KEY = "vibe-atlas-sidebar-collapsed";
const FINISHED_KEY = "vibe-atlas-sidebar-finished-open";
const MODULES_KEY = "vibe-atlas-sidebar-modules-open";

interface SidebarState {
  collapsed: boolean;
  finishedOpen: boolean;
  projectSort: ProjectSort;
  /** By project id: its modules opened (true) or folded (false) by hand; the others go by whether it has modules. */
  modulesOpen: Record<string, boolean>;
}

function readModulesOpen(): Record<string, boolean> {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(MODULES_KEY) ?? "{}");
    if (!saved || typeof saved !== "object") return {};
    return Object.fromEntries(Object.entries(saved).filter((e): e is [string, boolean] => typeof e[1] === "boolean"));
  } catch {
    return {};
  }
}

export const useSidebar = create<SidebarState>(() => ({
  collapsed: localStorage.getItem(KEY) === "1",
  finishedOpen: localStorage.getItem(FINISHED_KEY) === "1",
  projectSort: readProjectSort(),
  modulesOpen: readModulesOpen(),
}));

function saveModulesOpen(modulesOpen: Record<string, boolean>) {
  useSidebar.setState({ modulesOpen });
  localStorage.setItem(MODULES_KEY, JSON.stringify(modulesOpen));
}

/** Opens or folds a project's modules by hand, kept for that project. */
export function setModulesOpen(projectId: number, open: boolean) {
  saveModulesOpen({ ...useSidebar.getState().modulesOpen, [projectId]: open });
}

/** Lets a project's modules go by whether it has any again. */
export function resetModulesOpen(projectId: number) {
  const { [projectId]: _, ...rest } = useSidebar.getState().modulesOpen;
  if (_ !== undefined) saveModulesOpen(rest);
}

export function toggleSidebar() {
  const collapsed = !useSidebar.getState().collapsed;
  useSidebar.setState({ collapsed });
  localStorage.setItem(KEY, collapsed ? "1" : "0");
}

/** Shows the finished projects at the bottom of the list, or folds them away. */
export function toggleFinished() {
  const finishedOpen = !useSidebar.getState().finishedOpen;
  useSidebar.setState({ finishedOpen });
  localStorage.setItem(FINISHED_KEY, finishedOpen ? "1" : "0");
}

/** Orders the projects everywhere they are listed. */
export function setProjectSort(projectSort: ProjectSort) {
  useSidebar.setState({ projectSort });
  saveProjectSort(projectSort);
}
