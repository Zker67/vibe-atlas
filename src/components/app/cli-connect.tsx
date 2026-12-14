import { useCallback, useEffect, useState } from "react";
import { Copy, RefreshCw, TerminalSquare } from "lucide-react";
import { toast } from "sonner";
import { Atlas, type Setup } from "@/mygo";
import { run } from "@/lib/api";
import { askConfirm } from "@/state/dialogs";
import { copyText } from "@/components/editor/live-preview";
import { Button } from "@/components/ui/button";
import { AgentIcon } from "./agent-icon";

async function copySkill() {
  const text = await run(Atlas.cliSkill());
  if (text && (await copyText(text))) toast.success("已复制 SKILL.md");
}

/** The command and the two entry Skills are separate opt-in changes.
 * Keep removal available even after the user turns AI access off. */
export function CliConnect({ enabled }: { enabled: boolean }) {
  const [setup, setSetup] = useState<Setup | null>(null);
  const [busy, setBusy] = useState(true);
  const [failed, setFailed] = useState(false);
  const inspect = useCallback(() => run(Atlas.cliSetup()).then((state) => {
    setSetup(state ?? null);
    setFailed(!state);
    setBusy(false);
  }), []);
  useEffect(() => {
    void inspect();
  }, [inspect]);

  function change(target: string, install: boolean, title: string, description: string, path: string) {
    askConfirm({
      title: title + "？",
      description,
      body: <p className="rounded-md bg-muted px-3 py-2 font-mono text-xs break-all select-text">{path}</p>,
      confirmText: install ? "确认" : "移除",
      destructive: !install,
      onConfirm: async () => {
        setBusy(true);
        const next = await run(Atlas.setCLIIntegration(target, install));
        if (next) {
          setSetup(next);
          setBusy(false);
          toast.success("已更新，请重新打开终端和 AI 软件");
        } else {
          await inspect();
        }
      },
    });
  }

  const available = !!setup?.available;
  const needsFullPath = !!setup && (!setup.onPath || !!setup.conflict);
  const command = needsFullPath ? `& '${setup.program.replaceAll("'", "''")}' doctor` : "vibe-atlas doctor";
  return (
    <div className="flex flex-col gap-3 text-sm">
      <div className="flex flex-wrap items-center gap-2">
        <TerminalSquare className="size-4 text-muted-foreground" />
        <span className="font-medium">vibe-atlas</span>
        <span className="text-xs text-muted-foreground">
          {failed ? "检查失败" : !setup ? "正在检查…" : !available ? "未找到命令" : setup.onPath ? "已加入 PATH" : "未加入 PATH"}
        </span>
        <Button variant="ghost" size="xs" className="ml-auto" disabled={busy} onClick={() => {
          setBusy(true);
          void inspect();
        }}>
          <RefreshCw /> 重新检查
        </Button>
        {setup?.pathSupported && (
          <Button
            variant="outline"
            size="xs"
            disabled={busy || !!setup.pathProblem || (!available && !setup.onPath)}
            onClick={() =>
              change(
                "path",
                !setup.onPath,
                setup.onPath ? "从用户 PATH 移除命令目录" : "将命令目录加入用户 PATH",
                setup.onPath ? "保留程序和已安装的 Skill。新开的终端可能需要完整路径才能调用。" : "新开的终端和 AI 软件可以直接运行 vibe-atlas。只修改当前用户的 PATH。",
                setup.program.replace(/[/\\][^/\\]+$/, ""),
              )
            }
          >
            {setup.onPath ? "移出 PATH" : "加入 PATH"}
          </Button>
        )}
      </div>
      {setup && (
        <>
          {!available && <p className="text-xs text-destructive">请检查应用目录，保留安装包中的 bin 文件夹。</p>}
          {setup.pathProblem && <p className="text-xs text-destructive">{setup.pathProblem}</p>}
          {setup.conflict && (
            <p className="text-xs text-feature break-all select-text">
              PATH 会优先找到另一个同名命令，请用完整路径或调整顺序。{setup.conflict}
            </p>
          )}
          <div className="divide-y rounded-md border px-3">
            {setup.skills.map((skill) => {
              const name = skill.target === "codex" ? "Codex / 通用" : "Claude Code";
              const installed = skill.state === "current" || skill.state === "update";
              const action = skill.state === "update" ? "更新" : "安装";
              return (
                <div key={skill.target} className="flex items-center gap-2 py-2.5">
                  <AgentIcon agent={skill.target} />
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span>{name}</span>
                      <span className="text-xs text-muted-foreground">
                        {skill.state === "current" ? "已安装" : skill.state === "update" ? "可更新" : skill.state === "missing" ? "未安装" : "已保留"}
                      </span>
                    </div>
                    {skill.problem && <p className="mt-1 text-xs text-feature break-all">{skill.problem}</p>}
                    <p title={skill.path} className="mt-0.5 truncate text-xs text-muted-foreground select-text">{skill.path}</p>
                  </div>
                  {installed && (
                    <Button
                      variant="ghost"
                      size="xs"
                      disabled={busy}
                      aria-label={`移除 ${name} Skill`}
                      onClick={() => change(skill.target, false, `移除 ${name} Skill`, "只移除 Vibe Atlas 安装的入口文件，项目和 MCP 配置会保留。", skill.path)}
                    >
                      移除
                    </Button>
                  )}
                  {!skill.problem && skill.state !== "current" && (
                    <Button
                      variant="outline"
                      size="xs"
                      disabled={busy || !available}
                      aria-label={`${action} ${name} Skill`}
                      onClick={() => change(skill.target, true, `${action} ${name} Skill`, "写入当前用户的 Skill 入口。AI 使用时从本机程序读取指南，权限仍由上面的设置决定。", skill.path)}
                    >
                      {action} Skill
                    </Button>
                  )}
                </div>
              );
            })}
            <div className="flex items-center justify-between gap-2 py-2">
              <span className="text-muted-foreground">其他支持 Skill 的软件</span>
              <Button variant="ghost" size="xs" onClick={() => void copySkill()}>
                <Copy /> 复制 SKILL.md
              </Button>
            </div>
          </div>
          {available && (
            <>
              <p className="text-xs leading-relaxed text-muted-foreground">
                {enabled
                  ? "加入 PATH 并安装 Skill 后，重新打开 AI 软件。可在新的 PowerShell 里运行以下命令检查连接。"
                  : "关闭期间可以管理接入方式。要读取项目，请先在上面选择权限。"}
              </p>
              <div className="flex items-center gap-2 rounded-md bg-muted/60 px-3 py-1.5">
                <code className="min-w-0 flex-1 text-xs break-all select-text">{command}</code>
                <Button variant="ghost" size="icon-sm" aria-label="复制验证命令" title="复制验证命令"
                  onClick={() => void copyText(command).then((ok) => ok && toast.success("已复制验证命令"))}>
                  <Copy />
                </Button>
              </div>
            </>
          )}
        </>
      )}
    </div>
  );
}
