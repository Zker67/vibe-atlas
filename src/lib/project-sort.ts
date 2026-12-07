import { ArrowDownAZ, Flag, GripVertical, type LucideIcon } from "lucide-react";
import type { Project, ProjectStage } from "@/mygo";
import { STAGES } from "@/lib/labels";

// How the projects are ordered everywhere they are listed, kept on this
// machine: both windows read the same key.

export type ProjectSort = "stage" | "name" | "custom";

export interface ProjectSortInfo {
  value: ProjectSort;
  label: string;
  hint: string;
  icon: LucideIcon;
}

export const PROJECT_SORTS: ProjectSortInfo[] = [
  { value: "stage", label: "按阶段", hint: "同一阶段按名称", icon: Flag },
  { value: "name", label: "按名称", hint: "英文字母，中文拼音", icon: ArrowDownAZ },
  { value: "custom", label: "自定义", hint: "拖动项目就会切到这里", icon: GripVertical },
];

export const DEFAULT_PROJECT_SORT: ProjectSort = "stage";

const KEY = "vibe-atlas-project-sort";

export function readProjectSort(): ProjectSort {
  const saved = localStorage.getItem(KEY);
  return PROJECT_SORTS.some((s) => s.value === saved) ? (saved as ProjectSort) : DEFAULT_PROJECT_SORT;
}

export function saveProjectSort(sort: ProjectSort) {
  localStorage.setItem(KEY, sort);
}

const collator = new Intl.Collator("zh-Hans-CN", { numeric: true, sensitivity: "base" });
const HAN = /^\p{Script=Han}/u;

/** Names as Windows Explorer orders them: digits and Latin first, then Chinese by pinyin; v2 before v10. */
export function compareNames(a: string, b: string): number {
  const han = Number(HAN.test(a)) - Number(HAN.test(b));
  return han || collator.compare(a, b);
}

/** The chores (杂务) of an organization: its one place for what belongs to no project, with no stage and no folder. */
export const isChores = (p: Pick<Project, "kind">) => p.kind === "chores";

const stageRank = new Map<ProjectStage, number>(STAGES.map((s, i) => [s.value, i]));
const finished = (p: Project) => Number(p.stage === "finished");
const rank = (p: Project) => stageRank.get(p.stage) ?? 0;

/**
 * The projects in the order picked, the chores always first and the
 * finished ones always last. They come in the user's own order
 * (sort_order), which custom keeps.
 */
export function orderProjects(projects: Project[], sort: ProjectSort): Project[] {
  const list = [...projects];
  list.sort((a, b) => {
    const first = Number(isChores(b)) - Number(isChores(a));
    if (first) return first;
    const last = finished(a) - finished(b);
    if (last || sort === "custom") return last;
    return (sort === "stage" && rank(a) - rank(b)) || compareNames(a.name, b.name) || a.id - b.id;
  });
  return list;
}

/** A project set aside or finished: its name and icon fade, out of the way of those being worked on. */
export function stageFaded(stage: ProjectStage): boolean {
  return stage === "paused" || stage === "finished";
}

/** The classes of a faded project's icon. */
export const FADED_ICON = "opacity-60 grayscale";
