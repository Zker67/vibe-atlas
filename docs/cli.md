# 用 CLI + Skill 接入 Vibe Atlas

适用于能运行本机命令的 AI 软件，也可以直接在终端操作。已经配置 MCP 的软件可以继续使用原配置。两种方式都访问同一个本机服务，共用 **设置 → AI 接入** 里的权限和写入范围。一个任务选一种方式就够了。

升级后沿用原来的权限。切换「CLI + Skill」和「MCP」标签只会切换接入说明，安装或移除 Skill、修改 PATH 都不会改变权限。要同时停用两种方式，请把「AI 权限」设为「关闭」。写入范围只限制修改，开启只读及以上权限后仍可查看所有组织的项目。

## 安装和检查

1. 打开 Vibe Atlas，进入 **设置 → AI 接入**。初次试用可以选「只读」。想让 AI 记待办和补备注，选「可改内容」。需要切换状态、改项目阶段或把条目移入回收站时，选「完全」。
2. 选择 **CLI + Skill**。Windows 版已包含 `bin\vibe-atlas.exe`，点「加入 PATH」会把它所在的目录加入当前用户的 PATH。便携版请先解压到固定位置，保留 `bin` 文件夹。
3. 在「Codex / 通用」或「Claude Code」旁点「安装 Skill」，核对文件路径后确认。前者使用 `~/.agents/skills/vibe-atlas/SKILL.md`，其他读取该目录的助手也能发现它。Claude Code 默认使用 `~/.claude/skills/vibe-atlas/SKILL.md`，设置过 `CLAUDE_CONFIG_DIR` 时使用该目录下的 `skills`。其他软件可复制入口文件，自行放进它支持的 Skill 目录。
4. 重新打开终端和 AI 软件，在一个已绑定项目的目录运行以下命令。

```powershell
Get-Command vibe-atlas
vibe-atlas version
vibe-atlas doctor
vibe-atlas context --json
```

`doctor` 只检查正在运行的服务。连接成功时能看到程序版本、服务版本、权限、写入范围和能否识别会话。服务没启动时，`context` 等数据命令会尝试在托盘里启动应用。关闭 AI 接入后，服务拒绝访问。`skill`、`version` 和帮助始终在本地可读。

「重新检查」按 Windows 当前的系统和用户 PATH 查找同名命令。已经打开的终端和 AI 软件仍可能使用旧环境，请在新终端核对 `Get-Command` 显示的位置。若另一个同名命令排在前面，请调整顺序或在 PowerShell 里用 `& '应用目录\bin\vibe-atlas.exe' doctor`。设置页也可以直接复制检查命令。

## 常用操作

在 AI 软件里可以直接说「用 Vibe Atlas 看看这个项目有哪些待办」「把刚才的问题记成 Bug」「汇总这次对话的改动，先别打勾」。Skill 先用 `vibe-atlas context --json` 一次获取项目、权限、常用命令和写入规则。需要离线速查时用 `vibe-atlas skill`，详细内容按需查看 `skill rules`、`skill concepts`、`skill workflow`、`skill tools` 或 `skill philosophy`。`skill entry` 只输出入口文件。兼容命令 `guide` 保留服务端的 MCP 原文。

以下示例用 PowerShell。先用 `context` 确认项目。`matchedProject` 来自命令的当前工作目录，`openProject` 是主窗口正在看的项目。默认项目按目录匹配，未匹配时用 `--project` 指定项目 ID、名称或目录中的绝对路径。只限当前文件夹写入时，指定项目也不会放宽权限。

`projects` 和 `search` 可以单独用 `--org` 筛选。操作具体项目时，`--org` 与目标项目一起指定，组织名和 ID 都可用。例如把「个人」的杂务改名为「零碎」后，`items --project 零碎 --org 个人` 和 `items --project 杂务 --org 个人` 都能查到它。跨组织重名时请指定组织或直接用项目 ID。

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
vibe-atlas item status 128 scheduled --scheduled-at "2027-01-18 09:00" --repeat "every:2w:1,4 count:10"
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

以 Markdown 分隔线 `---` 开头的正文可直接传给 `--note`、`--append` 或 `--replace`。正文像选项时可用等号明确传值，如 `--append="--json 的用法"`，也可通过管道传入。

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

`--repeat` 让定时循环，要和 `scheduled`、`--scheduled-at` 一起用：`every:2d`（每 2 天）、`every:3h`（每 3 小时，`every:3h:09:00-18:00` 只在这段时间）、`every:1d:workdays`（工作日）、`every:2w:1,4`（每 2 周的周一和周四，1–7 是周一到周日）、`every:1m:15`（每月 15 号）、`every:1m:last`（每月最后一天）、`every:1m:3fri`（每月第 3 个周五，`lastfri` 是最后一个），可加 `@09:00`；后面可以跟 `until:2027-03-01`、`count:10`、`after-done`（按完成时间算），用空格隔开。也收 iCalendar RRULE（`FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH`）和 0.14.0 的 `daily`、`weekdays`、`weekly:1,4`、`monthly:15`。省略的部分取自 `--scheduled-at`；`off` 取消循环，不填时保留原来的循环。循环的条目标为 `done` 只完成这一轮，结果里的 `rounds` 写明下次时间，最后一轮写明循环结束；列表里循环的条目写「· 循环 每 2 周的周一、周四 09:00，共 10 次」。

## 会话与错误

- 命令优先用 `--session`，其次用 `VIBE_ATLAS_SESSION`，否则自动识别合法的 `CLAUDE_CODE_SESSION_ID` 或 `CODEX_THREAD_ID`。显式分组时仍标明可识别的客户端，收尾和撤回只看指定分组，无法通过 `--link-session` 绑定外层对话。新对话换一个名称。没有任何标识时，每条命令独立记录，`wrap-up` 会提示缺少会话。
- `--json` 在标准输出写一个对象。成功时是数据本身，失败时有 `error.code`、`error.message` 和可选的 `error.data`。普通文本模式的错误写到标准错误。退出码 0 成功，1 调用失败，2 参数错误，3 状态批量修改部分成功，查看 `items` 和 `failed`。
- `permission_denied` 检查权限和目录。`duplicate` 先读已有条目。`user_editing` 等待用户保存。`version_conflict` 重新读取并合并。`unknown_result` 先核实是否已写入，避免重复追加。`disabled` 表示未开启 AI 接入。
- 在「连接状态」看最近调用。CLI 执行完即断开，常驻连接列表只显示 MCP。同一会话有多个来源时，改动记录逐条标明来源。每条记录都可以单独撤回。同一会话还有多处可撤回时，显示「撤回这次会话」，包含当前筛选范围外的改动。一次批量创建也能一起撤回。

## 升级和移除

命令和用法指南随应用一起更新。若已安装旧版入口，在「设置 → AI 接入 → CLI + Skill」点「更新 Skill」，再重新打开 AI 软件。新版入口会直接用 `context --json` 获取项目和用法。遇到同名的个人文件、手动修改过的入口或链接，设置页会保留原文件并提示。

移动便携版或卸载前，可以从原程序的「CLI + Skill」移除已安装的入口和 PATH 条目。即使 AI 权限已关闭也能移除。不会删除项目或改写 MCP 配置。
