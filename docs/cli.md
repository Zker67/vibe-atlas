# 用 CLI + Skill 接入 Vibe Atlas

适用于能运行本机命令的 AI 软件，也可以直接在终端操作。已经配置 MCP 的软件可以继续使用原配置。两种方式都访问同一个本机服务，共用 **设置 → AI 接入** 里的权限和写入范围。一个任务选一种方式就够了。

升级后沿用原来的权限。切换「CLI + Skill」和「MCP」标签只会切换接入说明，安装或移除 Skill、修改 PATH 都不会改变权限。要同时停用两种方式，请把「AI 权限」设为「关闭」。写入范围只限制修改，开启只读及以上权限后仍可查看所有组织的项目。

## 安装和检查

1. 打开 Vibe Atlas，进入 **设置 → AI 接入**。初次试用可以选「只读」。想让 AI 记待办和补备注，选「可改内容」。需要切换状态、改项目阶段或把条目移入回收站时，选「完全」。
2. 选择 **CLI + Skill**。Windows 版已包含 `bin\vibe-atlas.exe`，点「加入 PATH」会把它所在的目录加入当前用户的 PATH。便携版请先解压到固定位置，保留 `bin` 文件夹。
3. 在 Codex 或 Claude Code 旁点「安装 Skill」，核对文件路径后确认。Codex 使用 `~/.agents/skills/vibe-atlas/SKILL.md`，其他读取该目录的助手也能发现它。Claude Code 默认使用 `~/.claude/skills/vibe-atlas/SKILL.md`，设置过 `CLAUDE_CONFIG_DIR` 时使用该目录下的 `skills`。其他软件可复制入口文件，自行放进它支持的 Skill 目录。
4. 重新打开终端和 AI 软件，在一个已绑定项目的目录运行以下命令。

```powershell
Get-Command vibe-atlas
vibe-atlas version
vibe-atlas doctor
vibe-atlas context --json
```

`doctor` 只检查正在运行的服务。连接成功时能看到程序版本、服务版本、权限、写入范围和能否识别会话。服务没启动时，`context` 等数据命令会尝试在托盘里启动应用。关闭 AI 接入后，服务拒绝访问。`skill`、`version` 和帮助始终在本地可读。

如果有同名命令，核对 `Get-Command` 显示的位置。设置页可以复制检查命令，不想改 PATH 时也可以在 PowerShell 里用 `& '应用目录\bin\vibe-atlas.exe' doctor`。Agent 需要能找到正确版本的 `vibe-atlas`。

## 常用操作

在 AI 软件里可以直接说「用 Vibe Atlas 看看这个项目有哪些待办」「把刚才的问题记成 Bug」「汇总这次对话的改动，先别打勾」。Skill 会引导它先读 `vibe-atlas skill` 获取当前版本的说明，再根据需要查看 `skill rules`、`skill concepts`、`skill workflow`、`skill tools` 或 `skill philosophy`。`skill entry` 只输出入口文件。`guide` 读取服务提供的原始 MCP 指南。

以下示例用 PowerShell。先用 `context` 确认项目。`matchedProject` 来自命令的当前工作目录，`openProject` 是主窗口正在看的项目。默认项目按目录匹配，未匹配时用 `--project` 指定项目 ID、名称或目录中的绝对路径。组织内的杂项用 `--project 杂务 --org 个人`。只限当前文件夹写入时，指定项目也不会放宽权限。

```powershell
vibe-atlas projects --include-finished
vibe-atlas project show
vibe-atlas items --status doing,todo --limit 20
vibe-atlas item show 128 --json
vibe-atlas search "快捷键"
vibe-atlas next
```

如果 `context --json` 给出 `suggestedSession`，在这段对话之后的所有命令上带同一个 `--session 名称`。手动使用终端时也可以先在当前 PowerShell 窗口设置一次。

```powershell
$env:VIBE_ATLAS_SESSION = (New-Guid).ToString()
vibe-atlas item add "优化快速记录窗口" --type improve
vibe-atlas item note 128 --append "已定位原因"
vibe-atlas item update 128 --module "界面" --type bug
vibe-atlas project update --append "已验证快捷键"
vibe-atlas wrap-up
```

`next` 和 `wrap-up` 只给出建议。下面这些命令会真正改变数据，示例里的 ID 需要换成目标条目。父项完成可能连带完成子项。进度由用户决定。

```powershell
vibe-atlas item status 128 doing
vibe-atlas item status 128 scheduled --scheduled-at "2027-01-15 10:00"
vibe-atlas item status 128,129 done
vibe-atlas item status 128 reopen
vibe-atlas module add "导航"
vibe-atlas item link 128 129
vibe-atlas item link 128 129 --remove
vibe-atlas item move 129 --anchor 128 --place inside
vibe-atlas item trash 129
```

### 长备注和批量创建

管道使用 UTF-8。Windows PowerShell 5.1 先在当前窗口执行 `$OutputEncoding = [System.Text.UTF8Encoding]::new($false)`。标准输入最多 1 MiB，编码后的整个请求也受服务 1 MiB 上限约束。替换正文须带刚读到的 `updatedAt`。

```powershell
Get-Content -Raw -Encoding utf8 ./note.md | vibe-atlas item note 128 --append -
$version = (vibe-atlas item show 128 --json | ConvertFrom-Json).item.updatedAt
Get-Content -Raw -Encoding utf8 ./note.md | vibe-atlas item note 128 --replace - --expected-updated-at $version

@'
[
  {"title":"优化项目列表","type":"improve"},
  {"title":"支持筛选","parentInBatch":1,"type":"feature"}
]
'@ | vibe-atlas item add --stdin --json
```

新建一次最多 50 条，使用 [create_items 的条目字段](../internal/mcp/tools_write.go)。`parentInBatch` 指向本批的第几条，从 1 开始，父项要在子项之前。批量里有相同未完成标题时整批拒绝。`item status` 按条执行，可能部分成功。

## 会话与错误

- 命令优先用 `--session`，其次用 `VIBE_ATLAS_SESSION`，否则自动识别合法的 `CLAUDE_CODE_SESSION_ID` 或 `CODEX_THREAD_ID`。自定名称只用于分组，不能用 `--link-session` 猜出链接。新对话换一个名称。没有任何标识时，每条命令独立记录，`wrap-up` 会提示缺少会话。
- `--json` 在标准输出写一个对象。成功时是数据本身，失败时有 `error.code`、`error.message` 和可选的 `error.data`。普通文本模式的错误写到标准错误。退出码 0 成功，1 调用失败，2 参数错误，3 状态批量修改部分成功，查看 `items` 和 `failed`。
- `permission_denied` 检查权限和目录。`duplicate` 先读已有条目。`user_editing` 等待用户保存。`version_conflict` 重新读取并合并。`unknown_result` 先核实是否已写入，避免重复追加。`disabled` 表示未开启 AI 接入。
- 在「连接状态」看最近调用。CLI 执行完即断开，常驻连接列表只显示 MCP。改动记录支持逐条撤回或撤回整个会话，后者包括当前筛选范围外的改动。

## 升级和移除

应用更新时，命令和用法指南随应用一起更新。入口文件有新版本时可以在设置中更新。遇到同名的个人文件、手动修改过的入口或链接，设置页会保留原文件并提示。

移动便携版或卸载前，可以从原程序的「CLI + Skill」移除已安装的入口和 PATH 条目。即使 AI 权限已关闭也能移除。不会删除项目或改写 MCP 配置。
