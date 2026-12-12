import { useEffect, useState } from "react";
import {
  BookOpen,
  Copy,
  Eye,
  FolderLock,
  History,
  KeyRound,
  Layers,
  PencilLine,
  Plug,
  PowerOff,
  ShieldCheck,
  TerminalSquare,
  type LucideIcon,
} from "lucide-react";
import { Atlas, type MCPStatus, type Scope, type Settings, type Tier } from "@/mygo";
import { run, runOk } from "@/lib/api";
import { copyText } from "@/components/editor/live-preview";
import { Button } from "@/components/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { useAtlas } from "@/state/atlas";
import { askConfirm, openAiChanges, openHelp } from "@/state/dialogs";
import { AgentIcon } from "./agent-icon";
import { SettingCard } from "./setting-card";
import { toast } from "sonner";

const TIERS: { value: Tier; label: string; icon: LucideIcon; hint: string }[] = [
  { value: "off", label: "关闭", icon: PowerOff, hint: "不开放给 AI" },
  { value: "read", label: "只读", icon: Eye, hint: "AI 能看所有项目和改进点，不能改" },
  { value: "edit", label: "可改内容", icon: PencilLine, hint: "还能记改进点、改标题和备注、改项目说明，不能改状态和阶段、不能删除" },
  { value: "full", label: "完全", icon: ShieldCheck, hint: "还能改状态、阶段和名称，把改进点移进回收站" },
];

const SCOPES: { value: Scope; label: string; icon: LucideIcon; hint: string }[] = [
  { value: "all", label: "全部项目", icon: Layers, hint: "AI 能改所有组织的项目" },
  { value: "folder", label: "只限当前文件夹的项目", icon: FolderLock, hint: "AI 只能改它所在文件夹绑定的项目，和那个组织的杂务" },
];

type Client = "claude-code" | "codex" | "json";

const CLIENTS: { value: Client; label: string; agent?: string }[] = [
  { value: "claude-code", label: "Claude Code", agent: "claude" },
  { value: "codex", label: "Codex", agent: "codex" },
  { value: "json", label: "其他" },
];

function saveTier(tier: Tier) {
  void run(Atlas.setMCPTier(tier)).then((s) => s && useAtlas.setState({ settings: s }));
}

function saveScope(scope: Scope) {
  void run(Atlas.setMCPScope(scope)).then((s) => s && useAtlas.setState({ settings: s }));
}

/** 设置 → AI 接入: how far AI apps may go through MCP, and how to connect them. */
export function AiPanel({ settings }: { settings: Settings }) {
  const tier = settings.mcpTier;
  const status = useMCPStatus();
  const pick = (v: string) => {
    if (!v || v === tier) return;
    const next = v as Tier;
    if (tier === "off") {
      askConfirm({
        title: `让 AI 通过 MCP 使用 Vibe Atlas（${TIERS.find((t) => t.value === next)!.label}）？`,
        description:
          "连上的 AI（如 Claude Code、Codex）会读到所有组织的项目和改进点；按这个权限，还能替你记录和修改。AI 的每次改动都会记下来，并在界面上标出来；删除只会进回收站；你正在编辑的备注 AI 改不了。随时可以在这里关闭。",
        confirmText: "开启",
        onConfirm: () => saveTier(next),
      });
      return;
    }
    saveTier(next);
  };
  return (
    <>
      <SettingCard
        title="AI 接入（MCP）"
        description="开启后，Claude Code、Codex 等 AI 编程软件可以通过 MCP 读取项目、知道你正在做的事，并按权限替你记录和修改。AI 会先读到 Vibe Atlas 的设计理念和规则。只在本机开放，带 token 校验。"
      >
        <ToggleGroup type="single" variant="outline" size="sm" className="self-start" value={tier} onValueChange={pick}>
          {TIERS.map((t) => (
            <ToggleGroupItem key={t.value} value={t.value} title={t.hint}>
              <t.icon />
              {t.label}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
        <p className="text-xs text-muted-foreground">{TIERS.find((t) => t.value === tier)!.hint}</p>
      </SettingCard>
      {tier !== "off" && <ScopeCard scope={settings.mcpScope} canWrite={tier !== "read"} />}
      {tier !== "off" && <ConnectCard status={status} />}
      {tier !== "off" && <StatusCard status={status} />}
      <div className="flex items-center gap-4 px-1">
        <button
          type="button"
          className="flex items-center gap-1.5 text-xs text-muted-foreground transition-colors hover:text-foreground"
          onClick={() => openAiChanges()}
        >
          <History className="size-3.5" />
          改动记录
        </button>
        <button
          type="button"
          className="flex items-center gap-1.5 text-xs text-muted-foreground transition-colors hover:text-foreground"
          onClick={() => openHelp("ai")}
        >
          <BookOpen className="size-3.5" />
          AI 会读到的说明
        </button>
      </div>
    </>
  );
}

/** Which projects AI apps may change: a guard, chosen while they may change any. */
function ScopeCard({ scope, canWrite }: { scope: Scope; canWrite: boolean }) {
  return (
    <SettingCard
      title="写入范围"
      description="防止 AI 改错项目的护栏，不是安全边界：本机上能读到 token 的程序照样能连。按 AI 软件启动时所在的文件夹判断，在没绑定项目的文件夹里打开的对话什么都改不了；读不受影响。"
    >
      <ToggleGroup
        type="single"
        variant="outline"
        size="sm"
        className="self-start"
        value={scope}
        disabled={!canWrite}
        onValueChange={(v) => v && v !== scope && saveScope(v as Scope)}
      >
        {SCOPES.map((s) => (
          <ToggleGroupItem key={s.value} value={s.value} title={s.hint}>
            <s.icon />
            {s.label}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      <p className="text-xs text-muted-foreground">{canWrite ? SCOPES.find((s) => s.value === scope)!.hint : "只读权限下 AI 什么都不能改，用不到写入范围"}</p>
    </SettingCard>
  );
}

/** The server's state, asked again every few seconds while shown. */
function useMCPStatus(): MCPStatus | null {
  const [status, setStatus] = useState<MCPStatus | null>(null);
  useEffect(() => {
    let live = true;
    const load = () =>
      Atlas.mcpStatus()
        .then((s) => live && setStatus(s))
        .catch(() => {});
    load();
    const timer = window.setInterval(load, 3000);
    return () => {
      live = false;
      window.clearInterval(timer);
    };
  }, []);
  return status;
}

function ConnectCard({ status }: { status: MCPStatus | null }) {
  const [client, setClient] = useState<Client>("claude-code");
  const [text, setText] = useState("");
  const [http, setHttp] = useState(false);
  useEffect(() => {
    let live = true;
    Atlas.mcpSetup(http ? "http" : client)
      .then((t) => live && setText(t))
      .catch(() => live && setText(""));
    return () => {
      live = false;
    };
  }, [client, http]);
  const hint =
    client === "json" && !http ? "粘贴进 AI 软件的 MCP 配置（多数软件用这个格式）。" : http ? "直接连 HTTP 地址时用；内含 token，不要发给别人。" : "在终端里运行一次。";
  return (
    <SettingCard
      title="接入 AI 软件"
      description="推荐用命令接入：AI 软件会启动 Vibe Atlas 程序本身做转接，Vibe Atlas 没开时会在托盘里静默启动，不用管端口和 token。"
    >
      <div className="flex flex-wrap items-center gap-2">
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={http ? "" : client}
          onValueChange={(v) => {
            if (!v) return;
            setClient(v as Client);
            setHttp(false);
          }}
        >
          {CLIENTS.map((c) => (
            <ToggleGroupItem key={c.value} value={c.value}>
              {c.agent ? <AgentIcon agent={c.agent} /> : <Plug />}
              {c.label}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
        <Button variant="ghost" size="sm" className="ml-auto text-muted-foreground" aria-pressed={http} onClick={() => setHttp((h) => !h)}>
          <TerminalSquare />
          {http ? "返回推荐方式" : "HTTP 方式"}
        </Button>
      </div>
      <div className="group relative">
        <pre className="max-h-40 overflow-auto rounded-md bg-muted/60 px-3 py-2.5 pr-10 font-mono text-xs leading-relaxed break-all whitespace-pre-wrap select-text">
          {text || " "}
        </pre>
        <Button
          variant="ghost"
          size="icon-sm"
          className="absolute top-1.5 right-1.5"
          aria-label="复制"
          title="复制"
          disabled={!text}
          onClick={() => void copyText(text).then((ok) => ok && toast.success("已复制"))}
        >
          <Copy />
        </Button>
      </div>
      <p className="text-xs text-muted-foreground">{hint}</p>
      {status?.dev && <p className="text-xs text-feature">这是开发版：它的数据和安装版分开，接入的也是开发版的数据。</p>}
    </SettingCard>
  );
}

function regenerate() {
  askConfirm({
    title: "重新生成 token？",
    description: "用 HTTP 方式接入的 AI 软件要用新的 token 重新配置。用命令接入的不受影响。",
    confirmText: "重新生成",
    onConfirm: async () => {
      if (await runOk(Atlas.regenerateMCPToken())) toast.success("已重新生成 token");
    },
  });
}

function StatusCard({ status }: { status: MCPStatus | null }) {
  const clients = status?.clients ?? [];
  return (
    <SettingCard
      title="连接状态"
      action={
        <Button variant="ghost" size="sm" className="text-muted-foreground" onClick={regenerate}>
          <KeyRound />
          重新生成 token
        </Button>
      }
    >
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1.5 text-sm">
        <dt className="text-muted-foreground">本机端口</dt>
        <dd className="meta-mono">{status?.port ? status.port : "未开启"}</dd>
        <dt className="text-muted-foreground">已连接</dt>
        <dd>
          {clients.length === 0 ? (
            <span className="text-muted-foreground">暂无</span>
          ) : (
            <span className="flex flex-wrap gap-1.5">
              {clients.map((c) => (
                <span key={`${c.name}-${c.since}`} className="flex items-center gap-1 rounded-md bg-muted/70 px-1.5 py-0.5 text-xs">
                  <AgentIcon agent={agentOf(c.name)} />
                  {c.name}
                </span>
              ))}
            </span>
          )}
        </dd>
        <dt className="text-muted-foreground">近 24 小时</dt>
        <dd>
          {status ? (
            <button type="button" className="transition-colors hover:text-foreground hover:underline" onClick={() => openAiChanges()}>
              AI 改动 {status.recentChanges} 次
            </button>
          ) : (
            "—"
          )}
        </dd>
      </dl>
      {status?.problem && <p className="text-xs text-destructive">{status.problem}</p>}
    </SettingCard>
  );
}

/** The agent icon for the name an AI app gave itself. */
export function agentOf(client: string): string {
  const c = client.toLowerCase();
  if (c.includes("claude")) return "claude";
  if (c.includes("codex")) return "codex";
  if (c.includes("gemini")) return "gemini";
  return "codeg";
}
