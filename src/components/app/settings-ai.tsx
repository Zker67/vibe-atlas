import { useEffect, useState, type ReactNode } from "react";
import {
  BookOpen,
  Check,
  Copy,
  Eye,
  FolderLock,
  History,
  KeyRound,
  Layers,
  Plug,
  ShieldCheck,
  TerminalSquare,
  Trash2,
  X,
  type LucideIcon,
} from "lucide-react";
import { Atlas, type MCPStatus, type Scope, type Settings, type Tier } from "@/mygo";
import { run, runOk } from "@/lib/api";
import { formatTime } from "@/lib/time";
import { MCP_ABILITIES, TIERS, tierAllows, tierInfo } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { copyText } from "@/components/editor/live-preview";
import { Button } from "@/components/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { useAtlas } from "@/state/atlas";
import { askConfirm, openAiChanges, openHelp } from "@/state/dialogs";
import { AgentIcon } from "./agent-icon";
import { CliConnect } from "./cli-connect";
import { aiClientName, aiTransport } from "./item-marks";
import { Bullets } from "./bullets";
import { SettingCard } from "./setting-card";
import { toast } from "sonner";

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

/** Both entry points use the same permissions and local service. */
export function AiPanel({ settings }: { settings: Settings }) {
  const tier = settings.mcpTier;
  const status = useMCPStatus();
  const pick = (v: string) => {
    if (!v || v === tier) return;
    const next = v as Tier;
    if (tier === "off") {
      askConfirm({
        title: "允许 AI 使用 Vibe Atlas？",
        description: "CLI 和 MCP 共用这份权限，只在本机生效。",
        body: <TierConsent tier={next} />,
        confirmText: "开启",
        onConfirm: () => saveTier(next),
      });
      return;
    }
    saveTier(next);
  };
  return (
    <>
      <SettingCard title="AI 权限" description="CLI 和 MCP 共用本机服务和权限，关闭后两种方式都不能访问项目。">
        <ToggleGroup type="single" variant="outline" size="sm" className="self-start" value={tier} onValueChange={pick}>
          {TIERS.map((t) => (
            <ToggleGroupItem key={t.value} value={t.value} title={t.hint}>
              <t.icon />
              {t.label}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
        {tier === "off" ? (
          <p className="text-xs text-muted-foreground">{tierInfo(tier).hint}</p>
        ) : (
          <TierAbilities tier={tier} className="rounded-md bg-muted/50 px-3 py-2.5 text-xs" />
        )}
      </SettingCard>
      {tier !== "off" && <ScopeCard scope={settings.mcpScope} canWrite={tier !== "read"} />}
      <ConnectCard status={status} enabled={tier !== "off"} />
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

/** What a tier lets AI apps do, and what not: a check or a cross a line. */
export function TierAbilities({ tier, className }: { tier: Tier; className?: string }) {
  return (
    <ul className={cn("flex flex-col gap-1.5", className)}>
      {MCP_ABILITIES.map((a) => {
        const ok = tierAllows(tier, a.need);
        return (
          <li key={a.label} className={cn("flex items-start gap-2", !ok && "text-muted-foreground/70")}>
            {ok ? (
              <Check aria-hidden className="mt-0.5 size-3.5 shrink-0 text-done" />
            ) : (
              <X aria-hidden className="mt-0.5 size-3.5 shrink-0" />
            )}
            <span>
              <span className="sr-only">{ok ? "能" : "不能"}：</span>
              {a.label}
            </span>
          </li>
        );
      })}
    </ul>
  );
}

/** What opening Vibe Atlas to AI apps at a tier means, for the confirm. */
function TierConsent({ tier }: { tier: Tier }) {
  const info = tierInfo(tier);
  return (
    <div className="flex flex-col gap-4">
      <ConsentBlock
        title="AI 能做的"
        aside={
          <span className="flex items-center gap-1 rounded-md bg-muted px-1.5 py-0.5 text-xs font-medium">
            <info.icon className="size-3" />
            {info.label}
          </span>
        }
      >
        <TierAbilities tier={tier} />
      </ConsentBlock>
      <ConsentBlock title="你始终掌控">
        {tier === "read" ? (
          <ConsentLine icon={Eye}>AI 只能看，不会改动任何内容</ConsentLine>
        ) : (
          <>
            <ConsentLine icon={History}>每次改动都有记录，界面上会标出来，可以撤回</ConsentLine>
            <ConsentLine icon={Trash2}>删除只会进回收站</ConsentLine>
            <ConsentLine icon={ShieldCheck}>你正在编辑的备注和项目说明，AI 改不了</ConsentLine>
          </>
        )}
      </ConsentBlock>
      <p className="text-xs text-muted-foreground">可以随时在 设置 → AI 接入 关闭。</p>
    </div>
  );
}

function ConsentBlock({ title, aside, children }: { title: string; aside?: ReactNode; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2">
      <h3 className="flex items-center justify-between gap-2 text-xs font-medium text-muted-foreground">
        {title}
        {aside}
      </h3>
      <div className="flex flex-col gap-1.5">{children}</div>
    </section>
  );
}

function ConsentLine({ icon: Icon, children }: { icon: LucideIcon; children: ReactNode }) {
  return (
    <p className="flex items-start gap-2">
      <Icon aria-hidden className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
      <span>{children}</span>
    </p>
  );
}

/** Which projects AI apps may change: a guard, chosen while they may change any. */
function ScopeCard({ scope, canWrite }: { scope: Scope; canWrite: boolean }) {
  return (
    <SettingCard title="写入范围" description="防止 AI 改错项目。只管改，不管读。">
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
      {canWrite ? (
        <Bullets
          items={[
            SCOPES.find((s) => s.value === scope)!.hint,
            scope === "folder" && "CLI 按执行命令的目录，MCP 按转接启动时的目录匹配项目",
            scope === "folder" && "目录没绑定项目时，什么都改不了",
            "这是护栏，不是安全边界：本机上能读到 token 的程序照样能连",
          ]}
        />
      ) : (
        <p className="text-xs text-muted-foreground">只读权限下 AI 什么都不能改，用不到写入范围</p>
      )}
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

function ConnectCard({ status, enabled }: { status: MCPStatus | null; enabled: boolean }) {
  const [method, setMethod] = useState("cli");
  return (
    <SettingCard title="接入方式" description="两种方式可以并存。每个 AI 软件接入一种即可。">
      <ToggleGroup type="single" variant="outline" size="sm" className="self-start" value={method} onValueChange={(v) => v && setMethod(v)}>
        <ToggleGroupItem value="cli"><TerminalSquare /> CLI + Skill</ToggleGroupItem>
        <ToggleGroupItem value="mcp"><Plug /> MCP</ToggleGroupItem>
      </ToggleGroup>
      {method === "cli" ? (
        <CliConnect enabled={enabled} />
      ) : enabled ? (
        <McpConnect />
      ) : (
        <p className="text-xs text-muted-foreground">先在上面选择权限，再复制 MCP 接入命令。</p>
      )}
      {status?.dev && <p className="text-xs text-feature">这是开发版，数据与安装版分开。</p>}
    </SettingCard>
  );
}

function McpConnect() {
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
  const command = !http && client !== "json";
  return (
      <ol className="flex flex-col gap-3.5">
        <ConnectStep n={1} title={http ? "直接连 HTTP 地址" : "选你用的 AI 软件"}>
          <div className="flex flex-wrap items-center gap-2">
            <ToggleGroup
              type="single"
              variant="outline"
              size="sm"
              value={http ? "" : client}
              onValueChange={(v) => {
                if (!v || (v === client && !http)) return;
                setText("");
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
            <Button variant="ghost" size="sm" className="ml-auto text-muted-foreground" aria-pressed={http} onClick={() => {
              setText("");
              setHttp((h) => !h);
            }}>
              <TerminalSquare />
              {http ? "返回推荐方式" : "HTTP 方式"}
            </Button>
          </div>
        </ConnectStep>
        <ConnectStep n={2} title={command ? "复制下面的命令" : http ? "复制地址和请求头" : "复制下面的配置"}>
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
          {http && <p className="text-xs text-muted-foreground">内含 token，不要发给别人。</p>}
        </ConnectStep>
        <ConnectStep n={3} title={command ? "在终端里运行一次" : "粘贴进 AI 软件的 MCP 配置"}>
          {client === "json" && !http && <p className="text-xs text-muted-foreground">多数 AI 软件用这个格式。</p>}
        </ConnectStep>
        <ConnectStep n={4} title="回到这里确认">
          <p className="text-xs text-muted-foreground">在下面的「连接状态」里看到它，就是连上了。</p>
        </ConnectStep>
      </ol>
  );
}

/** A step of connecting an AI app: its number and what to do, then what it needs. */
function ConnectStep({ n, title, children }: { n: number; title: string; children?: ReactNode }) {
  return (
    <li className="flex flex-col gap-2">
      <span className="flex items-center gap-2 text-sm">
        <span className="meta-mono grid size-5 shrink-0 place-items-center rounded-full bg-muted text-xs text-foreground">{n}</span>
        {title}
      </span>
      {children && <div className="flex flex-col gap-2 pl-7">{children}</div>}
    </li>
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
        <dt className="text-muted-foreground">MCP 连接</dt>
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
        <dt className="text-muted-foreground">最近调用</dt>
        <dd>
          {status?.lastCall.since
            ? `${aiClientName(status.lastCall.name)} · ${aiTransport(status.lastCall.name)} · ${formatTime(status.lastCall.since)}`
            : "暂无"}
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
