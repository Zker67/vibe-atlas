import type { ReactNode } from "react";
import { create } from "zustand";
import type { Module, Org, Project } from "@/mygo";

export interface ConfirmRequest {
  title: string;
  /** One or two sentences: what confirming does. */
  description?: string;
  /** Lists and the like, under the description, when a sentence is not enough. */
  body?: ReactNode;
  confirmText?: string;
  destructive?: boolean;
  onConfirm(): void | Promise<void>;
}

/** What the project dialog adds or edits: a new project, or this one. */
export interface ProjectRequest {
  project: Project | null;
}

/** What the module dialog adds or edits: a new module of the open project, or this one. */
export interface ModuleRequest {
  module: Module | null;
}

/** What the organization dialog adds or edits: a new organization, or this one. */
export interface OrgRequest {
  org: Org | null;
}

/** What the schedule dialog picks a time for: one or more items. */
export interface ScheduleRequest {
  ids: number[];
  currentAt?: number;
  /** The rule of the one recurring item, kept unless the user turns 循环 off. */
  currentRepeat?: string;
  title?: string;
}

/** What AI 改动记录 shows first: every change, or those of one item or project. */
export interface AiChangesRequest {
  target?: "item" | "project";
  targetId?: number;
  /** The item's title or project's name, to say whose changes show. */
  title?: string;
}

/** The tabs of 设置. */
export type SettingsTab = "general" | "appearance" | "items" | "ai" | "data" | "updates";

interface DialogsState {
  confirm: ConfirmRequest | null;
  project: ProjectRequest | null;
  module: ModuleRequest | null;
  org: OrgRequest | null;
  settings: boolean;
  settingsTab: SettingsTab;
  help: boolean;
  /** The section of 使用说明 to show first. */
  helpAt: string | null;
  /** The command palette (Ctrl+K): search everything, open or do it. */
  palette: boolean;
  /** The schedule picker dialog for items. */
  schedule: ScheduleRequest | null;
  /** AI 改动记录. */
  aiChanges: AiChangesRequest | null;
}

export const useDialogs = create<DialogsState>(() => ({
  confirm: null,
  project: null,
  module: null,
  org: null,
  settings: false,
  settingsTab: "general",
  help: false,
  helpAt: null,
  palette: false,
  schedule: null,
  aiChanges: null,
}));

/** Asks to confirm something that cannot be undone. */
export function askConfirm(request: ConfirmRequest) {
  useDialogs.setState({ confirm: request });
}

/** Opens the project dialog: to add a project, or to edit project's name, folder and icon. */
export function askProject(project: Project | null = null) {
  useDialogs.setState({ project: { project } });
}

/** Opens the module dialog: to add a module to the open project, or to edit module's name and icon. */
export function askModule(module: Module | null = null) {
  useDialogs.setState({ module: { module } });
}

/** Opens the organization dialog: to add an organization, or to edit org's name and icon. */
export function askOrg(org: Org | null = null) {
  useDialogs.setState({ org: { org } });
}

/** Opens or closes 设置, at the tab last shown; opening it closes 使用说明. */
export function openSettings(open = true) {
  useDialogs.setState(open ? { settings: true, help: false } : { settings: false });
}

/** Shows a tab of 设置, opening it if closed. */
export function showSettingsTab(tab: SettingsTab) {
  useDialogs.setState({ settings: true, settingsTab: tab, help: false });
}

/** Opens 使用说明, at a section if given; it closes 设置. */
export function openHelp(section?: string) {
  useDialogs.setState({ help: true, helpAt: section ?? null, settings: false });
}

export function closeHelp() {
  useDialogs.setState({ help: false });
}

/** Opens the command palette, or closes it when open. */
export function togglePalette() {
  useDialogs.setState((s) => ({ palette: !s.palette }));
}

export function closePalette() {
  useDialogs.setState({ palette: false });
}

/** Opens the schedule picker dialog for one or more items. */
export function askSchedule(request: ScheduleRequest) {
  useDialogs.setState({ schedule: request });
}

export function closeSchedule() {
  useDialogs.setState({ schedule: null });
}

/** Opens AI 改动记录: every change, or those of one item or project. */
export function openAiChanges(request: AiChangesRequest = {}) {
  useDialogs.setState({ aiChanges: request, palette: false });
}

export function closeAiChanges() {
  useDialogs.setState({ aiChanges: null });
}
