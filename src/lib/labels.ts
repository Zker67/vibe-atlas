import {
  Archive,
  Bug,
  CircleCheck,
  CircleDot,
  CirclePause,
  Circle,
  Clock,
  Eye,
  FlaskConical,
  Hammer,
  Lightbulb,
  NotebookPen,
  PencilLine,
  PowerOff,
  Rocket,
  ShieldCheck,
  Sparkles,
  type LucideIcon,
} from "lucide-react";
import type { ItemStatus, ItemType, ProjectStage, Tier } from "@/mygo";

export interface TypeInfo {
  value: ItemType;
  label: string;
  icon: LucideIcon;
  /** Text color, from the theme tokens. */
  text: string;
  /** Sets --chip, the color of .signal-chip and .signal-dot. */
  chip: string;
}

export const TYPES: TypeInfo[] = [
  { value: "improve", label: "改进", icon: Sparkles, text: "text-improve", chip: "[--chip:var(--improve)]" },
  { value: "bug", label: "bug", icon: Bug, text: "text-bug", chip: "[--chip:var(--bug)]" },
  { value: "feature", label: "新需求", icon: Lightbulb, text: "text-feature", chip: "[--chip:var(--feature)]" },
];

export function typeInfo(t: ItemType): TypeInfo {
  return TYPES.find((x) => x.value === t) ?? TYPES[0]!;
}

/** The next kind, for Tab in the fields that add items. */
export function nextType(t: ItemType, back = false): ItemType {
  const i = TYPES.findIndex((x) => x.value === t);
  const n = TYPES.length;
  return TYPES[(i + (back ? n - 1 : 1)) % n]!.value;
}

export interface StatusInfo {
  value: ItemStatus;
  label: string;
  icon: LucideIcon;
  text: string;
}

export const STATUSES: StatusInfo[] = [
  { value: "todo", label: "待办", icon: Circle, text: "text-muted-foreground" },
  { value: "scheduled", label: "定时", icon: Clock, text: "text-scheduled" },
  { value: "doing", label: "进行中", icon: CircleDot, text: "text-doing" },
  { value: "done", label: "完成", icon: CircleCheck, text: "text-done" },
];

export function statusInfo(s: ItemStatus): StatusInfo {
  return STATUSES.find((x) => x.value === s) ?? STATUSES[0]!;
}

export interface StageInfo {
  value: ProjectStage;
  label: string;
  icon: LucideIcon;
  /** Text color, from the theme tokens. */
  text: string;
  /** Sets --chip, the color of .signal-chip and .signal-text. */
  chip: string;
}

/** A project's stages, in the order a project goes through them. */
export const STAGES: StageInfo[] = [
  { value: "planning", label: "立项中", icon: NotebookPen, text: "text-feature", chip: "[--chip:var(--feature)]" },
  { value: "developing", label: "开发中", icon: Hammer, text: "text-improve", chip: "[--chip:var(--improve)]" },
  { value: "testing", label: "测试中", icon: FlaskConical, text: "text-doing", chip: "[--chip:var(--doing)]" },
  { value: "live", label: "上线中", icon: Rocket, text: "text-done", chip: "[--chip:var(--done)]" },
  { value: "paused", label: "搁置中", icon: CirclePause, text: "text-paused", chip: "[--chip:var(--paused)]" },
  { value: "finished", label: "完结", icon: Archive, text: "text-muted-foreground", chip: "[--chip:var(--muted-foreground)]" },
];

export function stageInfo(s: ProjectStage): StageInfo {
  return STAGES.find((x) => x.value === s) ?? STAGES[1]!;
}

export interface TierInfo {
  value: Tier;
  label: string;
  icon: LucideIcon;
  /** One line, for the tier's button. */
  hint: string;
}

/** How far AI apps may go through MCP, in the order each allows more. */
export const TIERS: TierInfo[] = [
  { value: "off", label: "关闭", icon: PowerOff, hint: "不开放给 AI" },
  { value: "read", label: "只读", icon: Eye, hint: "AI 只能看，不能改" },
  { value: "edit", label: "可改内容", icon: PencilLine, hint: "还能记录和修改内容，不能改状态、阶段，不能删除" },
  { value: "full", label: "完全", icon: ShieldCheck, hint: "还能改状态、阶段和名称，把改进点移进回收站" },
];

export function tierInfo(t: Tier): TierInfo {
  return TIERS.find((x) => x.value === t) ?? TIERS[0]!;
}

const tierRank = (t: Tier) => TIERS.findIndex((i) => i.value === t);

/** Whether tier t lets AI apps do what needs tier need. */
export function tierAllows(t: Tier, need: Tier): boolean {
  return t !== "off" && tierRank(t) >= tierRank(need);
}

/**
 * What AI apps may do, each with the least tier it needs; the one list the
 * consent, 设置 → AI 接入 and 使用说明 show. Keep it as internal/mcp/tier.go.
 */
export const MCP_ABILITIES: { label: string; need: Tier }[] = [
  { label: "看所有组织的项目、改进点、备注和总览", need: "read" },
  { label: "记新的改进点，改标题、类型、备注和链接", need: "edit" },
  { label: "补项目说明、建模块、设前置，移到其他模块或项目", need: "edit" },
  { label: "改状态和定时，改项目阶段和名称", need: "full" },
  { label: "把改进点移进回收站", need: "full" },
];

/** The name the pages give items without a module. */
export const UNSORTED = "未分类";
