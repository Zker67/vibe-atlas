# API 与接口说明

> 本文件维护项目的接口、数据结构和跨模块合同。

CLI + Skill 和 MCP 共用一个本机 MCP 接口（默认关闭，只监听本机，见下面「MCP」一节）。程序自己发起的对外请求只有检查和下载更新：读 `Zker67/vibe-atlas` 的 GitHub Releases 里公开的清单和更新包；此外只在用户操作时下载图片（`saveImageFrom`：粘贴网页内容里的图片、网络图片的「保存到本地」；网络图片点「加载」时由页面直接请求）。唯一的内部接口是：前端通过 MyGo 生成的 TypeScript 客户端 [`src/mygo.ts`](../src/mygo.ts) 调用 Go 端绑定的 `Atlas` 服务（[`atlas.go`](../atlas.go)）。

- `src/mygo.ts` 由 `bun run generate` 生成，不要手改；Go 端方法、类型、事件和注释改了以后重新生成。
- Go 端报错时，错误信息是写给用户看的中文，前端原样显示。

## 接口列表

方法名是生成后的 TypeScript 名称，Go 端对应首字母大写的同名方法。

| 分组 | 方法 | 说明 |
|---|---|---|
| 组织 | `orgs`、`createOrg`、`editOrg`、`deleteOrg`、`setProjectOrg`、`setCurrentOrg` | `orgs` 是全部组织，「个人」（`personal` 为真）在最前，其余按建立的先后。`createOrg(draft)` / `editOrg(id, draft)` 收 `OrgDraft`（`name`、`icon`），重名报错；`createOrg` 同时建好它的杂务。`deleteOrg(id)` 把它的项目移到「个人」并返回个数（不含杂务），它的杂务并进「个人」的杂务（模块按名称合并、改进点和回收站跟过去、流程图位置清掉、说明接在后面），删「个人」报错。`setProjectOrg(id, orgId)` 把项目移到另一个组织的最后，返回项目；杂务不能移，和那个组织的杂务同名时报错。`setCurrentOrg` 记下主窗口的当前组织（快速记录小窗跟着它），不发 `changed`；其余都发 `changed`（`projectId` 为 `0`） |
| 项目 | `projects`、`createProject`、`renameProject`、`setProjectDescription`、`setProjectStage`、`deleteProject`、`reorderProjects` | `projects` 是所有组织的项目，按用户排序，之后是各组织的杂务（`kind` 为 `chores`），前端按 `orgId` 筛出当前组织的，杂务固定在侧栏上方，完结的放到侧栏底部；`createProject(name)` 放进当前组织，阶段是立项中；重名报错（跨所有组织检查，在别的组织时提示里写出组织名；和所在组织的杂务同名也报错）。`setProjectStage(id, stage)` 收 `ProjectStage`，切到别的阶段时记下 `stageAt` 并追加一步阶段历程，切到当前阶段原样返回，未知的阶段报错，杂务报错。`deleteProject`、`chooseProjectFolder` 遇到杂务报错，`reorderProjects` 忽略杂务。`projectActivity(orgId, since)` 给「全部项目」用：组织里每个项目（按用户排序，杂务在最后）的 `ProjectActivity`，只读，不发 `changed`；组织不存在时报错。`orgItems(orgId)` 也给「全部项目」用：组织里所有项目的 `Item`，按进行中（开始时间）、待办（排序）、已完成（完成时间从新到旧）排，`note` 为空；只读，不发 `changed`；组织不存在时报错 |
| 项目文件夹 | `chooseProjectFolder`、`clearProjectFolder`、`openProjectFolder`、`newSessionInFolder` | 选择时弹出系统对话框，取消时原样返回项目；绑定时检测项目自己的图标，解除时清空检测结果；`newSessionInFolder` 按会话来源打开在这个文件夹新建会话的链接（Claude Code、Codex），没绑定、文件夹不存在、来源是 codeg 或不使用时报错 |
| 项目弹窗与图标 | `chooseFolder`、`addProject`、`editProject`、`setProjectIcon`、`detectProjectIcon`、`setModuleIcon`、`chooseIconImage` | `chooseFolder(current)` 只弹系统对话框并检测，不保存：返回 `FolderChoice`（`path`，取消时为空；`name` 文件夹名；`icon` 检测到的图标或空）。`addProject(draft)` / `editProject(id, draft)` 收 `ProjectDraft`（`name`、`folderPath`、`icon`、`orgId`：新建时放进的组织，`0` 是「个人」，编辑时不看；`stage`：新建时为空是立项中，编辑时为空不改，和原来不同时记下 `stageAt`），名称为空且有文件夹时用文件夹名，文件夹变了时 Go 重新检测图标。`detectProjectIcon(id)` 重新检测并返回项目。`chooseIconImage()` 选一张本机图片（PNG、JPG、WebP、GIF、SVG），PNG / JPG / GIF 缩到 128 像素以内存成 PNG，WebP 和 SVG 原样，返回 `image:<文件名>`，取消时返回空；不写进任何项目或模块 |
| 模块 | `modules`、`createModule`、`renameModule`、`deleteModule`、`reorderModules` | `deleteModule` 返回变成「未分类」的改进点条数 |
| 改进点 | `items`、`createItem`、`setItemTitle`、`setItemType`、`setItemModule`、`setItemNote`、`setItemDeeplink`、`setItemStatus`、`reopenItem`、`moveItem`、`mergeItems`、`moveItemToProject`、`deleteItem` | `items` 是项目的全部改进点（含子改进点），前端按 `parentId` 和 `sortOrder` 建树。`moveItem(id, anchorId, place)`：`place` 为 `before` / `after`（放到 anchor 同一层的前后）或 `inside`（成为 anchor 的最后一个子改进点）。`mergeItems(id, targetId)` 在 target 的位置新建父改进点并返回它；`unmergeItems(parentId)` 撤回最近一次合并（只认这一次，程序重启后就没有了），两条放回原处、删掉父改进点并返回这两条，父改进点合并后又加了子改进点、备注、链接、前置或改了状态时拒绝。`moveItemToProject` 带上子孙；`deleteItem` 让子改进点上移一层。`createItem` 可选 `status`（默认 `todo`）：`doing` 时开始时间、`done` 时完成时间记为创建时刻 |
| 定时与循环 | `scheduleItem`、`scheduleItems`、`scheduleItemRepeat`、`scheduleItemsRepeat`、`snoozeItem`、`unscheduleItem`、`dueItems`、`undoRound`、`itemRounds` | `scheduleItem(id, at)` 定时到 `at`（毫秒），循环的改进点保留规则；`scheduleItemRepeat(id, at, repeat)` 同时设循环规则（RRULE 子集，如 `FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0`，或简写 `every:2w:1,4@09:00 count:10`、0.14.0 的 `daily` / `weekly:1,4` 等，写法见 `store.RepeatHelp`；省略的部分取自 `at`，没写 `DTSTART` 时起点是 `at`；`""` 或 `off` 是单次），循环时实际时间是规则在 `at` 和现在之后的第一次（按完成时间算的是 `at` 本身，已过就从现在算），按这个结束条件一次都不会来时报错；存成带 `DTSTART` 的 RRULE 子集；带 `s` 的两个对多条、一个事务。`snoozeItem` 只推迟这一次。`unscheduleItem` 退回待办并清掉循环。循环的改进点 `setItemStatus(id, "done")` 完成这一轮：记一轮，回到 `scheduled`，时间推进到下一次，不连带子改进点；超过 `UNTIL` 或这条规则的轮数（`due_at` 不早于 `DTSTART` 的）到了 `COUNT` 时，这一轮完成后变成 `done`，规则保留，`undoRound` 能退回；`doing` 时保留这一轮的时间，`scheduled` 时清掉开始时间，`todo` 或从 `done` 改成别的状态时清掉循环。`undoRound(id)` 撤销最近一轮（回到那一轮的时间，开始过的回到进行中，时间已过的不再提醒）。`itemRounds(id)` 返回 `Rounds`（`total` 全部轮数、`thisRule` 当前规则算的轮数、`recent` 最近 10 轮） |
| 多条改进点 | `setItemsType`、`setItemsModule`、`moveItemsToProject`、`deleteItems` | 队列多选用：参数是 `ids`，每个方法在一个事务里完成，任何一条失败整组都不改，成功后每个涉及的项目只发一次 `changed`。`setItemsModule` 只改这些条目本身；`moveItemsToProject` 按 `ids` 的顺序排到目标项目最后，在另一条下面的跟着上级走、保持层级；`deleteItems` 让没删的子改进点上移到最近一层没删的上级的位置。批量改状态和拖动不新增接口，前端依次调用 `setItemStatus` / `reopenItem` / `moveItem` |
| 回收站 | `trashItems`、`trash`、`trashCount`、`restoreTrash`、`restoreBatch`、`purgeTrash`、`emptyTrash` | 界面上的普通删除走 `trashItems(ids)`：一个事务，子改进点照旧上移，返回批次号；`restoreBatch(batch)` 撤销这一次删除。`deleteItem` / `deleteItems` 是彻底删除（`Shift` 删除用）。`trash` 是所有项目的回收站条目（`TrashEntry`），最新的在前；`restoreTrash(ids)` 的 `ids` 是条目的 id，按删除的逆序放回，返回放回后的改进点（id 不变）；`purgeTrash`、`emptyTrash` 彻底删除，后者返回条数，都发 `changed`（`projectId` 为 `0`） |
| 复制与链接 | `copyItem`、`copyItems`、`openDeeplink`、`openLink` | `copyItem` 复制标题和备注（连同子改进点的清单和备注，不带链接）；`copyItems(ids)` 按 `ids` 的顺序把每条按 `copyItem` 的格式连起来，条与条之间用 `---` 分隔，在另一条下面的只出现在上级的清单里；`openDeeplink` 在开关打开时，子改进点没有链接就打开最近一层上级的；`file:` 链接打开前先检查文件是否存在。两种复制都把备注里的 `![](image:<文件名>)` 换成 `![](<图片的绝对路径>)`，另存的附件 `(<attachment:…>)` 换成 `(<文件的绝对路径>)`，网络图片和原地引用的文件不变。`openLink` 也认 `attachment:`（夹在文字里的附件链接），同 `openAttachment` |
| 备注图片 | `saveImage`、`saveImageFrom`、`chooseImages`、`imageBase`、`openImage` | `saveImage(data)` 收 base64 的图片内容（Go 端是 `[]byte`），按内容判断类型（PNG、JPG、WebP、GIF、BMP，最大 20 MB），存进数据目录的 `images/`，文件名是 SHA-256 前 16 位十六进制加扩展名，返回文件名；同一张图再存只更新修改时间。`saveImageFrom(src)` 保存粘贴内容里引用的图片：`http(s)` 地址由 Go 下载（15 秒超时），`file:` 地址读本机文件，其他地址拒绝，之后同 `saveImage`。`chooseImages()` 打开系统的选择文件窗口（可以多选），逐张保存后按顺序返回文件名，取消时返回空数组；有的保存失败时跳过，全部失败时报错。`imageBase` 是页面加载图片的地址前缀（Windows 上 `http://image.localhost/`，其他平台 `image://localhost/`），由 `image` 协议提供，只认 `images/` 里合法的文件名。`openImage(name)` 用系统默认程序打开 |
| 附件 | `attachFiles`、`attachClipboardFiles`、`fileInfo`、`storeAttachment`、`unstoreAttachment`、`openAttachment`、`showAttachmentInFolder`、`copyAttachment`、`setAttachMode` | 在 [`attachments.go`](../attachments.go)。`attachFiles(paths)` 处理拖进备注的本机路径（页面从 MyGo 的 `onFileDrop` 拿到），`attachClipboardFiles()` 处理剪贴板里复制的文件（页面拿不到路径，由 Go 读），没有文件时 `items` 为空。规则：文件夹原地引用；PNG、JPG、WebP、GIF、BMP 扩展名且内容确实是这几种、不超过 20 MB 的存成图片（`image` 字段）；其余按 `Settings.attachMode`：`copy` 且不超过 20 MB 时复制进 `files/<SHA-256 前 16 位十六进制>/<清理过的原文件名>`（控制字符、尖括号和 Windows 文件名里不能用的字符换成 `_`，最长 120 个字符、保留扩展名），原位置写进 `files/<哈希>.origin`，链接是 `attachment:<哈希>/<文件名>`；否则原地引用，链接是 `file:` 链接（`%`、`<`、`>` 转义，能放进尖括号）。返回 `Attached`。`fileInfo(links)` 按顺序返回 `FileInfo`。`storeAttachment(link)` 把 `file:` 链接的文件复制进来（最大 1 GB，文件夹不行），`unstoreAttachment(link)` 换回原位置（原位置不在时报错），都返回新的 `AttachedItem`。打开、在文件夹中显示、复制（放到剪贴板的是文件本身）时文件不在都报「找不到这个文件」。`setAttachMode(mode)` 只收 `copy` / `link`，发 `settingsChanged` |
| 存储空间 | `storageUsage`、`cleanStorage`、`compactDatabase` | 在 [`storage.go`](../storage.go)。`storageUsage()` 返回 `StorageUsage`，统计时也记下「第一次发现没人引用」的时间。`cleanStorage()` 立即按回收规则（见 [product.md](./product.md) 的「规则 → 数据」）清理一轮，返回 `CleanResult`；读不到快速记录小窗或主窗口队列底部输入框的草稿备注（各自页面的 `globalThis.atlasDraftNote()`，每个 2 秒超时）时 `skipped` 为真、什么都不删。`compactDatabase()` 执行 `VACUUM` 和 `wal_checkpoint(TRUNCATE)`，返回数据库三个文件变小的字节数 |
| 本机会话 | `listSessions`、`sessionsOf`、`setSessionSource` | 选择列表只读设置的来源（`claude` / `codex` / `codeg`），`""` 时列表为空。`listSessions(folder, all)` 按最近修改排序；`all` 为 `false` 且 `folder` 不为空时，只列 `cwd` 是这个文件夹或它里面的会话。`sessionsOf(links)` 按每条链接自身的来源返回本机会话，不受选择列表设置影响；只查询本批链接涉及的来源，一个来源失败不影响其他来源，找不到的链接不返回。读法见 [internal/sessions](../internal/sessions/README.md)。`openDeeplink` / `openLink` 遇到 `claude-session:<ID>` 时运行 `claude --desktop --resume <ID>`（工作目录是会话的 `cwd`，不弹控制台） |
| 前置 | `deps`、`addDep`、`removeDep` | `deps(projectId)` 是项目里的全部前置（`Dep`），最早建立的在前。`addDep(fromId, toId)` 让 `toId` 等 `fromId`：两条要在同一个项目、不是同一条、不是上下级、不会绕成一圈，否则报错；已经有了就原样返回。`removeDep` 没有也不报错。两者都发 `changed`。前置只用来提示，不改任何状态 |
| 流程图位置 | `canvas`、`setCanvas`、`clearCanvas` | `canvas(projectId)` 是项目里存过位置的改进点（`CanvasSpot`），没列出的由流程图自动排。`setCanvas(projectId, spots)` 一次存多条，不属于这个项目的（比如刚被删掉的）跳过，坐标超出 ±10⁷ 报错；`clearCanvas(projectId, ids)` 忘掉这些位置。只有主窗口的流程图用，**不发** `changed` |
| 总览 | `overview` | 由改进点即时汇总，不单独存储 |
| 搜索 | `allItems`、`searchNotes` | 命令面板用，都只读。`allItems()` 是所有组织所有项目的改进点（不带备注，不含回收站），顺序同 `items`，前端拿来匹配标题；`searchNotes(query)` 按空格拆词，返回备注里每个词都出现的改进点（ASCII 不分大小写，不含回收站），按最近改动排，最多 30 条，每条是 `NoteHit` |
| 设置 | `settings`、`setShortcut`、`setBossKey`、`pauseShortcut`、`setTheme`、`setShareLinks`、`setTrashDays`、`setCurrentProject`、`setCurrentOrg`、`openDataFolder` | 新快捷键注册失败时保留原来的；快速记录和老板键不能相同；`setBossKey("")` 清除老板键；`pauseShortcut` 在录制新快捷键时临时释放两个全局快捷键；`setTrashDays` 只收 `0`（一直保留）、`7`、`30`、`90`，改短时立刻清理超期的条目 |
| 背景与透明度 | `chooseWallpaper`、`clearWallpaper`、`setWallpaperLook`、`setGlass`、`setWindowOpacity`、`previewWindowOpacity` | `chooseWallpaper` 打开系统的选择文件窗口，取消时返回原设置；图片只收 PNG、JPG、WebP、GIF、BMP，最大 20 MB，并按内容校验类型。数值超出范围时由 Go 限制到范围内。`previewWindowOpacity` 只改窗口，不保存 |
| 检查更新 | `updateState`、`checkForUpdates`、`installUpdate`、`setUpdateCheck` | 在 [`updates.go`](../updates.go)。`checkForUpdates` 是用户手动检查：不能自动更新的版本报「不能自动更新」，检查失败报「检查更新失败：<原因>」（网络问题和 5xx 先自动重试，共 3 次）。`setUpdateCheck(check, hours)`：`check` 为 `off` / `launch` / `interval`，`hours` 只收 `1`、`6`、`24`（不论哪种方式都保存），立刻生效。`installUpdate` 立刻返回，在后台下载、校验签名、替换，经 `updateChanged` 报告进度，装好后自动重启；还没找到新版本时报错 |
| AI 改动记录 | `aiChanges`、`undoAIChange`、`undoAISession` | 在 [`mcp_host.go`](../mcp_host.go)。`aiChanges(filter)`：`AIChangeFilter` 的 `projectId`、`session`、`agentSession`（AI 软件的一个对话）、`target` + `targetId`（某一条或某个项目），都为零值时列全部，最后的在前，`limit` 为 `0` 时最多 500 条；返回 `AIChangeEntry[]`，`text` 是写好的一句话。`undoAIChange(id, force)` 撤回一条，`undoAISession(session, force)` 撤回一次转接里还没撤回的全部（最后一处先撤），都在一个事务里；返回 `UndoResult`。不带 `force` 时，只要有冲突（AI 改过之后对象又被改过）就什么都不做、返回冲突；带 `force` 时照样撤回。撤回后发 `changed` |
| AI 接入 | `setMCPTier`、`setMCPScope`、`mcpStatus`、`mcpSetup`、`regenerateMCPToken`、`setEditing` | 在 [`mcp_host.go`](../mcp_host.go)。`setMCPTier(tier)` 收 `off` / `read` / `edit` / `full`，`off` 时停止服务，其他档位开启服务（第一次开启时生成 token）并按档位增删工具，发 `settingsChanged`，返回 `Settings`。`setMCPScope(scope)` 收 `all` / `folder`（写入范围，见下面「MCP」），立即生效，发 `settingsChanged`，返回 `Settings`。`mcpStatus()` 返回 `MCPStatus`，设置页打开时每 3 秒问一次。`mcpSetup(client)` 返回接入方式的文字：`claude-code` 是 `claude mcp add --scope user --transport stdio vibe-atlas -- "<程序路径>" mcp`，`codex` 是 `codex mcp add vibe-atlas -- "<程序路径>" mcp`，`json` 是 `mcpServers` 配置，`http` 是地址和带 token 的请求头（以及 Claude Code 的 HTTP 接入命令）。`regenerateMCPToken()` 换 token，服务用新 token 重开；转接在下一次调用时读到新 token 接着用。`setEditing(kind, id, on)`：`kind` 为 `note`（改进点的备注）或 `description`（项目说明），编辑器获得焦点时 `on` 为真、之后每分钟再报一次，失焦且保存完、或编辑器关闭时为假；10 分钟没再报算结束；这期间 MCP 改这段文字返回 `user_editing` |
| CLI + Skill | `cliSetup`、`setCLIIntegration`、`cliSkill` | [cli_setup.go](../cli_setup.go) 提供命令和 Skill 状态、安装或移除、读取入口。`setCLIIntegration(target, install)` 只接受 `path`、`codex`、`claude` 三个固定目标，页面不能指定任意写入路径。 |
| 快速记录 | `captureItem`、`openCapture`、`hideCapture`、`showMain` | `captureItem` 同 `createItem`，并记住这次的项目；小窗会一起传可选的 `note`、`deeplink`、`status`。`openCapture(projectId, moduleId, status)` 是队列分组的 `+`：呼出小窗并预设项目、模块（`0` 为未分类）和状态（`""` 当作 `todo`，其他未知状态报错），项目不存在时报错 |

## 事件

| 事件 | 发给谁 | 内容 |
|---|---|---|
| `changed` | 所有窗口 | `{ projectId }`：这个项目的模块或改进点变了；`0` 表示项目列表变了（重命名、删除模块也用 `0`）。窗口收到后重新读取 |
| `settingsChanged` | 所有窗口 | 新的设置 |
| `updateChanged` | 所有窗口 | 新的 `UpdateState`：检查、发现新版本、下载进度、失败、马上重启 |
| `captureShown` | 快速记录小窗 | `{ orgId, projectId, moduleId, status, asked }`：主窗口的当前组织（小窗先列它的项目），以及每次呼出时建议记到的这个组织里的项目（主窗口当前项目 → 上次记录的项目 → 第一个项目；组织里没有项目时是它的杂务）、模块（快捷键呼出时为 `0`）和状态（快捷键呼出时为 `todo`）。`asked` 为真表示由 `openCapture` 呼出，这时这些位置优先于草稿原来的位置 |

## 数据结构

字段的完整定义和注释见 [`src/mygo.ts`](../src/mygo.ts)。时间都是 Unix 毫秒，`0` 表示没有。

| 结构 | 主要字段 |
|---|---|
| `Project` | `id`、`name`、`description`（Markdown）、`folderPath`、`folderExists`、`icon`（用户选的，`""` 是自动）、`detectedIcon`（文件夹里检测到的，`image:<文件名>` 或空）、`orgId`（所在的组织）、`kind`（`project` 项目 / `chores` 组织的杂务：没有阶段和文件夹，不能删除、不能移到别的组织）、`stage`（`planning` 立项中 / `developing` 开发中 / `testing` 测试中 / `live` 上线中 / `paused` 搁置中 / `finished` 完结）、`stageAt`（到这个阶段的时间）、`sortOrder`、`counts` |
| `Org` | `id`、`name`、`icon`（`""` 是默认图标）、`personal`（是不是「个人」）、`createdAt` |
| `Module` | `id`、`projectId`、`name`、`icon`（`""` 是默认图标）、`sortOrder`、`counts` |
| 图标的取值 | `""`（默认）、`lucide:<名称>`（内置图标，名称同 lucide-react）、`emoji:<emoji>`（最多 12 个码位）、`image:<文件名>`（数据目录 `images/` 里的图片，图标可以是 `.svg`，备注里的图片不收 SVG）。Go 端 `internal/store/icons.go` 校验，前端 `src/lib/icons.ts` 解析；不认识的内置图标名显示成默认图标 |
| `Item` | `id`、`projectId`、`parentId`（`0` 是顶层）、`moduleId`（`0` 是未分类）、`type`（`improve` / `bug` / `feature`）、`status`（`todo` / `doing` / `scheduled` / `done`）、`title`、`note`、`deeplink`、`sortOrder`、`createdAt`、`startedAt`、`doneAt`、`scheduledAt`、`remindedAt`、`repeat`（循环规则，RRULE 子集，如 `FREQ=WEEKLY;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900`，`""` 不循环；最后一轮完成后的 `done` 条目也留着）、`updatedAt`、`aiChange`（最后一次改动是 AI 通过 MCP 做的时候才有，`AIChange`） |
| `Rounds` | `total`（完成了几轮）、`recent`（最近 10 轮，新的在前，每轮 `dueAt`、`startedAt`、`doneAt`） |
| `AIChange` | `client`（AI 软件报的名字，如 `claude-code`）、`action`（用的工具，如 `set_item_status`）、`at`。`Project` 也有同样的 `aiChange`；撤回过的改动不算 |
| `AIChangeEntry` | `id`、`at`、`client`、`session`（一次 MCP 转接或一组 CLI 命令）、`agentSession`（AI 软件的对话链接，没有时 `""`）、`action`、`target`、`targetId`、`projectId`、`projectName`（项目删了是 `""`）、`orgId`、`title`（改进点标题 / 模块名 / 项目名，对象不在了用记录里的）、`gone`（对象已不在：删除或在回收站）、`undoneAt`（撤回时间，没撤回是 `0`）、`canUndoTogether`（本条和同一会话的至少一条其他记录尚未撤回，包括筛选范围外的记录）、`text`（如「把『切枪卡顿』标为完成」） |
| `UndoResult` | `undone`（撤回了的记录 id）、`conflicts`（`UndoIssue`：`changeId`、`reason`，之后又被改过的）、`skipped`（撤回不了的及原因，如改进点已经不在、模块里已经有改进点、已经撤回过） |
| `MCPStatus` | `tier`、`port`（没在服务时为 `0`）、`clients`（`Client`：`name`、`since`）、`problem`（开不起来的原因）、`program`（程序路径）、`dev`（开发版）、`recentChanges`（近 24 小时 AI 改动的次数） |
| `Session` | `agent`（图标用：`claude`、`codex`、`gemini`，或 codeg 里其他 agent 的名字）、`id`、`title`、`cwd`、`updatedAt`、`link`（`codeg://session/<id>`、`codex://threads/<id>` 或 `claude-session:<id>`） |
| `Overview` | `totals`、`modules`（每个模块的数量，最后是未分类）、`types`、`doing`、`done`、`ready`（设了前置、前置都已完成的待办，按待办的顺序）、`stages`（阶段历程，`StageStep` 列表，最早的在前） |
| `StageStep` | `stage`、`at`（到这个阶段的时间） |
| `ProjectActivity` | `projectId`、`lastActive`（项目本身或它的改进点最近一次改动的时间）、`done`（`since` 以来每条已完成改进点的完成时间，最早的在前；按天分组由前端按本地时间做） |
| `NoteHit` | `itemId`、`snippet`（备注里第一个词前后各至多 18 个字，换行和连续空白并成一个空格，截断处加「…」） |
| `Dep` | `fromId`（前置，先做的那条）、`toId`（等它的那条）、`createdAt` |
| `CanvasSpot` | `itemId`、`x`、`y`：方块左上角在流程图上的坐标（像素） |
| `TrashEntry` | `id`（条目的 id）、`batch`（同一次删除的条目相同）、`deletedAt`、`item`（删除时的 `Item`，`parentId` 是当时的上级）、`lifted`（当时上移的子改进点条数） |
| `Settings` | `shortcut`、`defaultShortcut`、`shortcutError`、`bossKey`（老板键，默认 `""` 即不设置）、`bossKeyError`、`theme`、`wallpaper`、`glass`、`windowOpacity`（40–100，默认 100）、`shareLinks`（子改进点沿用上级的链接，默认 `true`）、`sessionSource`（会话来源，`""` / `claude` / `codex` / `codeg`，默认 `""`）、`trashDays`（回收站保留天数，`0` 是一直保留，默认 `30`）、`attachMode`（粘贴和拖入的文件，`copy` 另存到软件 / `link` 原地引用，默认 `copy`）、`updateCheck`（自动检查更新，`off` / `launch` / `interval`，默认 `launch`）、`updateInterval`（定时检查的间隔小时数，`1` / `6` / `24`，默认 `24`）、`lookDefaults`、`dataDir`、`currentProjectId`、`currentOrgId`（主窗口的当前组织，没设过或已删除时是「个人」）、`mcpTier`（AI 接入的权限，`off` / `read` / `edit` / `full`，默认 `off`）、`mcpScope`（AI 能改哪些项目，`all` / `folder`，默认 `all`） |
| `StorageUsage` | `total`；`parts`（`StoragePart`：`kind` 为 `database` / `images` / `files` / `wallpapers` / `other`，`bytes`，`count` 是图片张数或附件文件个数）；`reclaim`（`Reclaim`：没人引用的 `count`、`bytes`，下一轮会删的 `readyCount`、`readyBytes`，还在保护期里的最早什么时候能删 `nextAt`，没有时为 `0`）；`databaseFree`（空页数 × 页大小）；`graceMinutes`（保护期，60）；`lastClean` |
| `CleanResult` | `at`（本次运行还没清理过时为 `0`）、`deleted`、`freed`（字节）、`manual`（用户点的）、`skipped`（读不到草稿，没有删除） |
| `Attached` | `items`（`AttachedItem`）、`problems`（没能添加的文件和原因，写给用户看的） |
| `AttachedItem` | `image`（存成图片时是图片文件名，其余字段为空）、`name`（原文件名，作链接文字）、`link`（`attachment:` 或 `file:` 链接）、`stored`（另存在软件里） |
| `FileInfo` | `link`、`name`、`path`（本机路径）、`folder`（原地引用的所在文件夹）、`exists`、`dir`、`size`、`stored`、`canUnstore`（另存的、原位置还在）、`canStore`（原地引用的文件、不是文件夹、不超过 1 GB） |
| `Wallpaper` | `url`（页面加载图片的地址，没有图片时为空；Windows 上是 `http://wallpaper.localhost/<文件>`，其他平台是 `wallpaper://localhost/<文件>`）、`name`（原文件名）、`look` |
| `WallpaperLook` | `enabled`（是否显示）、`blur`（0–40 px）、`opacity`（0–100）、`scale`（0 为铺满窗口，否则 20–300 %）、`x`、`y`（0–100 %）；默认显示、不模糊、不透明度 100、铺满、居中 |
| `Glass` | `blur`（内容面板 0–60 px，框架取它的 60%）、`panel`、`frame`（内容面板和框架的不透明度，0–100）；默认 32 / 90 / 64 |
| `UpdateState` | `version`（当前版本）、`enabled`（能否自动更新）、`phase`（`idle` / `checking` / `available` / `downloading` / `restarting` / `failed`）、`available`（新版本号或空）、`progress`（0–1）、`error`（安装失败的原因） |
| `LookDefaults` | `wallpaperLook`、`glass`、`windowOpacity`、`minWindowOpacity`：设置里「恢复默认」用的值 |

状态切换时的时间规则：变成进行中记录 `startedAt` 并清空 `doneAt`；变成完成记录 `doneAt`；退回待办两者都清空。`reopenItem` 把完成的改进点送回完成前的状态：`startedAt` 不为 0（在进行中时完成）就回到进行中并保留 `startedAt`，否则回到待办；只清空 `doneAt`，不是完成的不变。

## CLI

[命令行合同和示例](./cli.md)覆盖标准输入、JSON 输出、退出码和会话。`bin/vibe-atlas.exe` 以独立参数调用 `Vibe Atlas.exe cli`，特殊命令 `mcp` 直接转给已有的 stdio 入口。数据操作通过同一个本机 MCP 服务调用一次工具或获取提示词，关闭连接，不重发结果不明的写入。

- `context --json` 的 `guide` 和 `commands` 按实际开放的工具给出 CLI 用法，省略读取 MCP 原文的兼容命令 `guide`。`suggestedSession` 只在没有身份时提供。显式的 `--session` 或 `VIBE_ATLAS_SESSION` 优先于对话链接。稳定标识由带类型前缀的名称或对话链接的摘要生成，放入 `X-Vibe-Atlas-Bridge` 用于撤回。
- `client` 使用 `vibe-atlas-cli/codex`、`vibe-atlas-cli/claude` 或 `vibe-atlas-cli/terminal`。显式分组时保留识别出的客户端，省略 `X-Vibe-Atlas-Agent-Session`，避免混入外层对话。底层调用仍是 MCP，`ai_changes.source` 不变。`mcpStatus().lastCall` 在内存中保存最近一次请求的来源和时间，不保存参数。
- 业务错误保留 MCP 客户端原有的提示，并在 `_meta["vibe-atlas/error"]` 中提供结构化的 `code`、`message` 和可选 `data`。CLI 根据错误码和调用方式给出命令行提示，保留结构化详情和用户原文。

## MCP

给 Claude Code、Codex 这类 AI 编程软件用的接口，代码在 [`internal/mcp`](../internal/mcp/README.md)，接进程序在 [`mcp_host.go`](../mcp_host.go)。默认关闭；设置 → AI 接入 选了权限后，程序在窗口就绪后于后台开启服务。

| 项 | 合同 |
|---|---|
| 传输 | 桌面程序提供 Streamable HTTP：`http://127.0.0.1:<端口>/mcp`，默认端口 `47767`，被占用时随机；必须带 `Authorization: Bearer <token>`，`Host` 不是本机地址时 403，浏览器的跨站请求被拒，请求体最大 1 MB。推荐的接入方式是 stdio 转接：AI 软件运行 `<程序> mcp`，转接读数据目录的 `mcp.json` 找到端口和 token，程序没运行时，AI 软件第一次 `tools/call` 或 `prompts/get` 才用 `--background` 在托盘里静默启动它（不弹主窗口），最多等 15 秒；`initialize`、列工具、列提示词这类 AI 软件自己发的请求不启动程序。AI 接入没打开或连不上时，转接在本进程里提供一个替代服务：工具、提示词和说明照「完全」档列出（Claude Code 收到 `list_changed` 不刷新延迟加载的工具目录，所以不只列 `get_context`），除 `get_guide` 外调用都返回原因；之后每次调用前转接重新看一次 `mcp.json`，能连上就换成真的服务。服务端旧协议的会话空闲 30 分钟关闭；转接每 5 分钟 `ping` 一次保住会话，连接没了（程序重启、换 token、关了又开、会话过期）就在下一次调用时重新连上：旧协议先重放 AI 软件当初的 `initialize` 和 `notifications/initialized`，新协议（2026-07-28）没有会话，直接连；换了连接后给 AI 软件发 `tools/list_changed`、`prompts/list_changed`、`resources/list_changed`。只有请求确实没送到（连不上、401、404）时才重发一次，送到之后断开的调用返回「Vibe Atlas 刚刚重启或断开」，不重发，免得写两次；正在等回复的 `subscriptions/listen` 在重连后重新发出 |
| `mcp.json` | 数据目录里，`{ pid, enabled, port, token, version }`；关闭时只有 `pid`、`enabled: false`、`version`；程序退出时删除 |
| 说明 | 连接时的 `instructions`（设计初衷、结构、状态和阶段的区别、7 条规矩）；资源 `atlas://guide/philosophy`、`concepts`、`rules`、`workflow`、`tools`；工具 `get_guide(topic?)`：不带主题返回目录（每节一句什么时候看），带主题返回那一节，`all` 返回全部 |
| 档位 | `read`：7 个读工具；`edit`：再加 `create_items`（只能建成待办）、`update_item`、`update_project`（只改说明）、`create_module`、`link_items`、`move_items`；`full`：再加 `set_item_status`、`trash_items`，`create_items` 能带状态，`update_project` 能改阶段和名称。档位不允许的工具不出现在工具列表里，档位变化时发 `tools/list_changed` |
| 读工具 | `get_context(cwd?)`：当前组织、按工作目录匹配到的项目（文件夹相同或在里面，取最深的）、主窗口打开的项目、所有组织的进行中（`doing`，这次对话在做的标 `mine` 排在前面，最多 50 条，`doingTotal` 是总数）、已到点的定时（`due`，最多 30 条，`dueTotal`）、当前档位、写入范围（`scope`：`all` / `folder`，`scopeLabel`，`folder` 时 `writable` 列出能改的项目）和能用的工具。`list_projects(org?, stage?, includeFinished?)`。`get_project(project, org?)`：说明、阶段历程、模块、类型分布、进行中（`doing`）、可以开始（`ready`）、没被前置挡住的待办（`unblocked`：按队列顺序，带 `depth`，「可以开始」的标 `ready`）、定时（`scheduled`），各最多 30 条并带总数（`doingTotal`、`readyTotal`、`unblockedTotal`、`scheduledTotal`），最近完成 10 条。`list_items(project, status?, type?, module?, cursor?, limit?)`：按队列的顺序（每条后面紧跟子改进点，带 `depth` 和 `prerequisites`），每页默认 80 条，`limit` 1–200，`total` 是符合条件的总数。`get_item(id)`：备注（图片和另存的附件换成本机路径，超过 2 万字截断）、上级、子改进点、前置、后续。`search(query, org?, limit?)`：先标题后备注。`get_guide(topic?)`。列表里的改进点都是 `ItemLine`：`id`、`where`（跨项目的列表才有，组织 › 项目）、`parentId`、`depth`、`title`、`type`、`status`、`module`、`prerequisites`、`hasNote`、`hasLink`，定时的才有 `scheduledAt`、`due`，还有 `ready`、`mine`；值为空的字段省略。完整的内容（备注、链接、时间、AI 改动）用 `get_item` 看 |
| 写工具 | `create_items(project, items[])`：最多 50 条，一个事务；同一个上级下（`parent`、`parentInBatch` 或项目顶层）已经有标题相同（去掉首尾空格、合并空格、英文不分大小写、去掉结尾标点）的未完成改进点，或者这一批里前后两条重复时，整批拒绝，返回 `duplicate`；某条带 `allowDuplicate: true` 时这条不查；标题相近（短的一方至少 6 个字、被另一方包含）的不拒绝，新建的那条在返回的 `similar` 里列出最多 3 条；`parentInBatch` 指向本批前面的一条，`module` 按 id 或名称、`createModule` 时没有就新建；每条也收 `linkSession`、`images`（同下）。`update_item(id, title?, type?, module?, deeplink?, linkSession?, note?, images?, noteMode?, expectedUpdatedAt?)`：`linkSession` 把当前对话的链接写进链接（和 `deeplink` 二选一，拿不到时报错）；`images` 是本机图片的完整路径，最多 10 张，按粘贴图片的规则存进 `images/`，以 `![](image:<名字>)` 接在这次的备注后面（整段替换时不收）；备注默认追加（空一行），`replace` 必须带 `expectedUpdatedAt`；带了版本号时先比较。`set_item_status(ids[], status, scheduledAt?, repeat?)`：`todo` / `doing` / `done` / `scheduled` / `reopen`，每条一个事务，逐条执行，返回成功的和失败的；`repeat` 只和 `scheduled` 一起用（`off` 取消循环，不填保留原来的），`create_items` 的每条也收 `repeat`；循环的改进点标为 `done` 时完成这一轮，返回的 `rounds` 写明下次时间，记录里 `after.round` 为真，撤回时删掉这一轮、放回原来的时间和规则。`ItemLine`、`ItemView` 带 `repeat`、`repeatLabel`，`get_item` 对循环的改进点给 `rounds`（`total`、`thisRule`、`lastDone`）；最后一轮完成时 `rounds` 写明循环结束、已标为完成。`update_project(project, description?, descriptionMode?, expectedUpdatedAt?, stage?, name?)`。`create_module(project, name)`：已有同名的直接返回。`link_items(before, after, remove?)`。`move_items(ids[], project? \| anchor + place)`：整批一个事务，有一条移不了就都不移。`trash_items(ids[])`：进回收站，返回批次号 |
| 事务 | 每个写工具从读数据、检查、改到记 `ai_changes` 都在一个事务里（`Backend.Atomic`），任何一步失败整次回滚，不留记录；事务提交后才通知窗口刷新（每个项目一次）、撤掉对应的提醒、唤醒定时器。例外是 `set_item_status`，每条各自一个事务 |
| 写入范围 | 设置 `mcpScope`：`all`（默认）或 `folder`。`folder` 时写工具只能改转接带来的工作目录（`X-Vibe-Atlas-Cwd`，不看参数里的 `cwd`）匹配到的项目，以及它所在组织的杂务；改别的返回 `permission_denied`，附 `{ scope, target, matched }`；没有转接带来的目录（直连 HTTP）或目录没绑定项目时什么都不能改。读不受限制 |
| 枚举 | 状态、类型、阶段、`noteMode` / `descriptionMode`、`place`、`get_guide` 的主题在输入 schema 里写成 `enum`（`server.go` 的枚举表是唯一出处），传错的值由 SDK 在进处理函数前拒绝，错误文字里列出可选值；不填的可空参数照样能传 `null` |
| 项目参数 | `project` 收 id、名称（不分英文大小写）、项目文件夹里的路径，或「杂务」/ `chores`（默认当前组织）。`org` 按组织 id 或名称限定匹配范围，不能与目标项目冲突。改名的杂务仍可用原别名定位。跨组织重名时要求指定组织或项目 id。 |
| 返回 | `structuredContent` 带输出 schema，同时有一段文本，内容就是同一份 JSON（SDK 的默认做法，不另写文字摘要）；时间是本地 ISO 8601，`updatedAt` 是毫秒，作版本号用 |
| 错误 | 规则错误原样返回 `store` 的中文信息；四种固定错误码写在错误文字开头并附 JSON：`permission_denied`（附当前和需要的档位；写入范围不允许时附 `scope`、`target`、`matched`）、`user_editing`（用户正在编辑这条备注或项目说明）、`version_conflict`（附当前内容和 `updatedAt`）、`duplicate`（附 `duplicates`：每条的 `index`（从 1 起）、`title`、已有的 `existing`；和这一批前面重复时 `existing.id` 为 `0`） |
| 留痕 | 每次写都记一条 `ai_changes`（客户端名称、会话、AI 软件的对话、工具、改前改后的字段、改之前的 `updated_at`）；改内容和状态的，`at` 等于对象改完后的 `updated_at`，界面据此标出「AI 改过」；移动和前置不改 `updated_at`，只记下来，不出标记。保留 90 天。记录和业务改动在同一个事务里，记录写不上整次回滚。`session` 是一次转接（转接的 `X-Vibe-Atlas-Bridge`；直连 HTTP 时是服务端的会话），程序中途重启也不变；`agent_session` 是 AI 软件的对话链接（`X-Vibe-Atlas-Agent-Session`，没有时为空） |
| 提示词 | `start_next(project?)`：项目取参数，没有就按转接带来的工作目录匹配，再没有用主窗口打开的项目；列出进行中和没被前置挡住的待办（「可以开始」的标 ★ 排在前面，最多 30 条），说明流程（等用户选、标为进行中、整理成提示词、链接对话）。`wrap_up`：列出这次对话的改动（`Describe` 写的句子；有对话链接时按 `agent_session` 找，隔天接着聊也算，没有时按这次转接），进行中的分成「这次对话在做的」和「其他进行中的」，只让 AI 问前者要不要标完成，说明收尾流程。档位不是 `off` 时提供，文字按档位写（不能改状态时让用户自己改），档位变化时发 `prompts/list_changed` |
| 转接带的信息 | 转接在每个请求上加 `X-Vibe-Atlas-Bridge`（转接进程启动时随机生成的十六进制 id，同一次转接的改动算一次会话）、`X-Vibe-Atlas-Cwd`（工作目录，URL 转义）和 `X-Vibe-Atlas-Agent-Session`（AI 软件的对话链接：读环境变量 `CLAUDE_CODE_SESSION_ID`，Claude Code 给它启动的 MCP 服务都设了；也认 `CODEX_THREAD_ID`，以实际传入为准）。`linkSession` 先用这个链接；没有时，Claude Code / Codex 按工作目录找 30 分钟内改过的最新对话；都没有就报错。「这次对话在做的」（`mine`）：进行中的改进点里，链接就是这个对话的，或这次对话（有对话链接按它，没有按这次转接）改过、还没撤回的。服务端只认格式对的值：转接 id 最长 64 位十六进制，对话链接要能解析成会话、最长 4096 字节，工作目录最长 4096 字节 |

## 数据库

SQLite 文件，表结构在 [`internal/store/store.go`](../internal/store/store.go)：

| 表 | 说明 |
|---|---|
| `orgs` | 组织：`name` 不区分英文大小写唯一，`icon` 是用户选的图标；`id = 1` 是「个人」，建表时插入，不能删除 |
| `projects` | `kind` 是 `project`（项目）或 `chores`（组织的杂务，部分唯一索引 `projects_chores` 保证每个组织一个）；项目名在 `kind = 'project'` 之间不区分英文大小写唯一（跨所有组织，部分唯一索引 `projects_by_name`），杂务的名字只由 `internal/store/projects.go` 检查不和本组织的项目重名；`org_id` 是所在的组织（默认 1，不设外键：SQLite 开着外键时加带 `REFERENCES` 的列只能默认空值，由 `internal/store/orgs.go` 保证指向存在的组织，删除组织时先把项目移到「个人」、杂务并进「个人」的杂务）；`icon` 是用户选的图标，`detected_icon` 是文件夹里检测到的（换文件夹时清空）；`stage` 是阶段（`CHECK` 只收六个值；杂务存 `developing`，只是占位），`stage_at` 是到这个阶段的时间 |
| `project_stages` | 阶段历程：每次到一个阶段一行（`project_id`、`stage`、`at`）；删除项目时一起删除；升级到版本 9 时每个项目写入当前阶段一行 |
| `modules` | 同一项目内模块名唯一；删除项目时一起删除；`icon` 是用户选的图标 |
| `items` | 删除项目时一起删除；删除模块时 `module_id` 置空（未分类）；`type`、`status` 有取值约束。`parent_id` 指向上级改进点（空是顶层），`sort_order` 是同一个上级下的顺序；`auto_title` 为 1 表示标题由程序按子改进点生成，用户改名后为 0；`done_with` 指向带着它一起完成的上级改进点（空表示不是跟着完成的），那条上级撤回完成时它跟着撤回，手动改状态或上级删除时清空；`repeat_rule` 是循环规则（RRULE 子集加 `DTSTART`，空表示不循环，在定时或进行中的条目上有，最后一轮完成后的 `done` 条目也留着），程序在代码里检查写法；部分索引 `items_recurring` 只收有规则的条目 |
| `trash` | 回收站：删除时的整行内容，加上 `batch`、`deleted_at`、`item_id`（恢复时用回这个 id；新改进点的 id 跳过回收站里的，所以不会被占用）、当时的上级 `parent_id` 和它的 `parent_created`（创建时间，分辨后来占用同一 id 的条目）、在同级里的位置 `place`、`lifted`（上移的子改进点）和 `carried`（它带着完成的条目），后两项是 `{"id","created"}` 的 JSON 列表；`deps` 是它的前置和后续（`{"id","created","next"}`，`next` 为真表示对方等它），`canvas_x`、`canvas_y` 是它在流程图上的位置（没存过时为空）。删除项目时一起删除；模块、上级不设外键，恢复时检查还在不在 |
| `item_rounds` | 循环的改进点完成的每一轮：`item_id`（外键级联删除）、`due_at`（这一轮原定的时间）、`started_at`（没开始过为 `0`）、`done_at`；按 `(item_id, done_at)` 建索引。进回收站时存进 `trash.rounds`（`{"due","started","done"}` 的 JSON 列表），恢复时放回 |
| `item_deps` | 前置：`to_id` 等 `from_id`，`(from_id, to_id)` 是主键，两条不能相同；两头外键级联删除（彻底删除改进点或删除项目时一起删掉）。同一个项目、不绕圈、不是上下级由 `internal/store/deps.go` 在建立时检查 |
| `item_canvas` | 改进点在流程图上的位置（`x`、`y`，像素），外键级联删除；移到其他项目时清掉 |
| `ai_changes` | AI 通过两种入口调用本机服务做的改动：`at`、`source`（目前只有 `mcp`）、`client`、`action`、`target`（`item` / `project` / `module` / `dep`）、`target_id`、`project_id`、`before`、`after`（改了的字段，JSON；移动记下原来的项目、上级、模块和前后两条）、`session`（一次转接）、`agent_session`（AI 软件的对话链接，没有时 `''`）、`prev_at`（改之前的 `updated_at`，撤回时放回去）、`undone_at`（撤回时间）。不设外键，对象删了记录还在；按 `(target, target_id, at)`、`at`、`(session, id)` 建索引，`agent_session` 不为空的按 `(agent_session, id)` 建部分索引；超过 90 天的每小时清理；`before` / `after` 里的 `image:` 算作图片的引用 |
| `settings` | 键值对：快捷键、主题、背景图片的文件名和显示方式、毛玻璃、窗口不透明度、当前项目、当前组织、上次快速记录的项目、回收站保留天数、自动检查更新的方式和间隔、AI 接入的档位（`mcpTier`）、写入范围（`mcpScope`）和 token（`mcpToken`） |

连接参数：外键开启、WAL、`synchronous=FULL`，单连接。

## 变更规则

- 结构版本记在 SQLite 的 `user_version`（当前为 16；版本 2 加了 `parent_id`、`auto_title`，版本 3 加了 `done_with`，版本 4 加了 `trash` 表，版本 5 加了项目的 `icon`、`detected_icon` 和模块的 `icon`，版本 6 加了 `item_deps`、`item_canvas` 表和回收站的 `deps`、`canvas_x`、`canvas_y`，版本 7 加了 `orgs` 表和项目的 `org_id`，原有项目都归到「个人」，版本 8 加了项目的 `stage`、`stage_at`，原有项目都是开发中、`stage_at` 取创建时间，版本 9 加了 `project_stages` 表，版本 10 让 `projects.stage` 和 `project_stages.stage` 收 `paused`，版本 11 重建 `projects` 加了 `kind`、去掉名称的 `UNIQUE` 换成两个部分唯一索引，并给每个组织建好杂务，组织里已经有叫「杂务」的项目时叫「杂务 2」，版本 12 重建 `items` 让 `status` 收 `scheduled` 并加了 `scheduled_at`、`reminded_at`，版本 13 加了 `ai_changes` 表，版本 14 加了 `ai_changes.agent_session` 和它的部分索引，版本 15 加了 `items.repeat_rule`、`item_rounds` 表和回收站的 `repeat_rule`、`rounds`，版本 16 加了部分索引 `items_recurring`，打开时（设置标记 `repeatRulesRewritten`，只做一次）把 0.14.0 写法的规则换成 RRULE 子集，起点取定时时间，读不懂的清掉）。改表结构时在 `migrations` 末尾追加一段迁移，每段迁移和版本号在同一个事务里提交，失败时数据库保持原样。SQLite 改不了 `CHECK` 等约束，要按官方流程重建表：把迁移号加进 `rebuilds`，它在固定的一条连接上关掉外键执行（开着外键删 `projects` 会级联删掉模块和改进点），提交前用 `PRAGMA foreign_key_check` 检查引用，之后重新打开外键。
- 数据文件的版本比程序新时拒绝打开，不覆盖。
- 计划阶段的草案写入 `plans/`；确定后的长期合同同步到本文件。
