# API 与接口说明

> 本文件维护项目的接口、数据结构和跨模块合同。

本项目没有对外 API（不做 agent 集成，也不开本地服务）。程序自己发起的对外请求只有检查和下载更新：读 `Zker67/vibe-atlas` 的 GitHub Releases 里公开的清单和更新包；此外只在用户操作时下载图片（`saveImageFrom`：粘贴网页内容里的图片、网络图片的「保存到本地」；网络图片点「加载」时由页面直接请求）。唯一的内部接口是：前端通过 MyGo 生成的 TypeScript 客户端 [`src/mygo.ts`](../src/mygo.ts) 调用 Go 端绑定的 `Atlas` 服务（[`atlas.go`](../atlas.go)）。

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
| 设置 | `settings`、`setShortcut`、`setBossKey`、`pauseShortcut`、`setTheme`、`setEffects`、`setBackground`、`setShareLinks`、`setTrashDays`、`setCurrentProject`、`setCurrentOrg`、`openDataFolder` | 新快捷键注册失败时保留原来的；快速记录和老板键不能相同；`setBossKey("")` 清除老板键；`pauseShortcut` 在录制新快捷键时临时释放两个全局快捷键；`setTrashDays` 只收 `0`（一直保留）、`7`、`30`、`90`，改短时立刻清理超期的条目 |
| 背景与透明度 | `chooseWallpaper`、`clearWallpaper`、`setWallpaperLook`、`setGlass`、`setWindowOpacity`、`previewWindowOpacity` | `chooseWallpaper` 打开系统的选择文件窗口，取消时返回原设置；图片只收 PNG、JPG、WebP、GIF、BMP，最大 20 MB，并按内容校验类型。数值超出范围时由 Go 限制到范围内。`previewWindowOpacity` 只改窗口，不保存 |
| 检查更新 | `updateState`、`checkForUpdates`、`installUpdate`、`setUpdateCheck` | 在 [`updates.go`](../updates.go)。`checkForUpdates` 是用户手动检查：不能自动更新的版本报「不能自动更新」，检查失败报「检查更新失败：<原因>」（网络问题和 5xx 先自动重试，共 3 次）。`setUpdateCheck(check, hours)`：`check` 为 `off` / `launch` / `interval`，`hours` 只收 `1`、`6`、`24`（不论哪种方式都保存），立刻生效。`installUpdate` 立刻返回，在后台下载、校验签名、替换，经 `updateChanged` 报告进度，装好后自动重启；还没找到新版本时报错 |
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
| `Item` | `id`、`projectId`、`parentId`（`0` 是顶层）、`moduleId`（`0` 是未分类）、`type`（`improve` / `bug` / `feature`）、`status`（`todo` / `doing` / `done`）、`title`、`note`、`deeplink`、`sortOrder`、`createdAt`、`startedAt`、`doneAt`、`updatedAt` |
| `Session` | `agent`（图标用：`claude`、`codex`、`gemini`，或 codeg 里其他 agent 的名字）、`id`、`title`、`cwd`、`updatedAt`、`link`（`codeg://session/<id>`、`codex://threads/<id>` 或 `claude-session:<id>`） |
| `Overview` | `totals`、`modules`（每个模块的数量，最后是未分类）、`types`、`doing`、`done`、`ready`（设了前置、前置都已完成的待办，按待办的顺序）、`stages`（阶段历程，`StageStep` 列表，最早的在前） |
| `StageStep` | `stage`、`at`（到这个阶段的时间） |
| `ProjectActivity` | `projectId`、`lastActive`（项目本身或它的改进点最近一次改动的时间）、`done`（`since` 以来每条已完成改进点的完成时间，最早的在前；按天分组由前端按本地时间做） |
| `NoteHit` | `itemId`、`snippet`（备注里第一个词前后各至多 18 个字，换行和连续空白并成一个空格，截断处加「…」） |
| `Dep` | `fromId`（前置，先做的那条）、`toId`（等它的那条）、`createdAt` |
| `CanvasSpot` | `itemId`、`x`、`y`：方块左上角在流程图上的坐标（像素） |
| `TrashEntry` | `id`（条目的 id）、`batch`（同一次删除的条目相同）、`deletedAt`、`item`（删除时的 `Item`，`parentId` 是当时的上级）、`lifted`（当时上移的子改进点条数） |
| `Settings` | `shortcut`、`defaultShortcut`、`shortcutError`、`bossKey`（老板键，默认 `""` 即不设置）、`bossKeyError`、`theme`、`effects`（视觉效果，默认 `false`）、`background`（`grid` / `waves`，默认 `grid`）、`wallpaper`、`glass`、`windowOpacity`（40–100，默认 100）、`shareLinks`（子改进点沿用上级的链接，默认 `true`）、`sessionSource`（会话来源，`""` / `claude` / `codex` / `codeg`，默认 `""`）、`trashDays`（回收站保留天数，`0` 是一直保留，默认 `30`）、`attachMode`（粘贴和拖入的文件，`copy` 另存到软件 / `link` 原地引用，默认 `copy`）、`updateCheck`（自动检查更新，`off` / `launch` / `interval`，默认 `launch`）、`updateInterval`（定时检查的间隔小时数，`1` / `6` / `24`，默认 `24`）、`lookDefaults`、`dataDir`、`currentProjectId`、`currentOrgId`（主窗口的当前组织，没设过或已删除时是「个人」） |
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

## 数据库

SQLite 文件，表结构在 [`internal/store/store.go`](../internal/store/store.go)：

| 表 | 说明 |
|---|---|
| `orgs` | 组织：`name` 不区分英文大小写唯一，`icon` 是用户选的图标；`id = 1` 是「个人」，建表时插入，不能删除 |
| `projects` | `kind` 是 `project`（项目）或 `chores`（组织的杂务，部分唯一索引 `projects_chores` 保证每个组织一个）；项目名在 `kind = 'project'` 之间不区分英文大小写唯一（跨所有组织，部分唯一索引 `projects_by_name`），杂务的名字只由 `internal/store/projects.go` 检查不和本组织的项目重名；`org_id` 是所在的组织（默认 1，不设外键：SQLite 开着外键时加带 `REFERENCES` 的列只能默认空值，由 `internal/store/orgs.go` 保证指向存在的组织，删除组织时先把项目移到「个人」、杂务并进「个人」的杂务）；`icon` 是用户选的图标，`detected_icon` 是文件夹里检测到的（换文件夹时清空）；`stage` 是阶段（`CHECK` 只收六个值；杂务存 `developing`，只是占位），`stage_at` 是到这个阶段的时间 |
| `project_stages` | 阶段历程：每次到一个阶段一行（`project_id`、`stage`、`at`）；删除项目时一起删除；升级到版本 9 时每个项目写入当前阶段一行 |
| `modules` | 同一项目内模块名唯一；删除项目时一起删除；`icon` 是用户选的图标 |
| `items` | 删除项目时一起删除；删除模块时 `module_id` 置空（未分类）；`type`、`status` 有取值约束。`parent_id` 指向上级改进点（空是顶层），`sort_order` 是同一个上级下的顺序；`auto_title` 为 1 表示标题由程序按子改进点生成，用户改名后为 0；`done_with` 指向带着它一起完成的上级改进点（空表示不是跟着完成的），那条上级撤回完成时它跟着撤回，手动改状态或上级删除时清空 |
| `trash` | 回收站：删除时的整行内容，加上 `batch`、`deleted_at`、`item_id`（恢复时用回这个 id；新改进点的 id 跳过回收站里的，所以不会被占用）、当时的上级 `parent_id` 和它的 `parent_created`（创建时间，分辨后来占用同一 id 的条目）、在同级里的位置 `place`、`lifted`（上移的子改进点）和 `carried`（它带着完成的条目），后两项是 `{"id","created"}` 的 JSON 列表；`deps` 是它的前置和后续（`{"id","created","next"}`，`next` 为真表示对方等它），`canvas_x`、`canvas_y` 是它在流程图上的位置（没存过时为空）。删除项目时一起删除；模块、上级不设外键，恢复时检查还在不在 |
| `item_deps` | 前置：`to_id` 等 `from_id`，`(from_id, to_id)` 是主键，两条不能相同；两头外键级联删除（彻底删除改进点或删除项目时一起删掉）。同一个项目、不绕圈、不是上下级由 `internal/store/deps.go` 在建立时检查 |
| `item_canvas` | 改进点在流程图上的位置（`x`、`y`，像素），外键级联删除；移到其他项目时清掉 |
| `settings` | 键值对：快捷键、主题、视觉效果、背景图片的文件名和显示方式、毛玻璃、窗口不透明度、当前项目、当前组织、上次快速记录的项目、回收站保留天数、自动检查更新的方式和间隔 |

连接参数：外键开启、WAL、`synchronous=FULL`，单连接。

## 变更规则

- 结构版本记在 SQLite 的 `user_version`（当前为 11；版本 2 加了 `parent_id`、`auto_title`，版本 3 加了 `done_with`，版本 4 加了 `trash` 表，版本 5 加了项目的 `icon`、`detected_icon` 和模块的 `icon`，版本 6 加了 `item_deps`、`item_canvas` 表和回收站的 `deps`、`canvas_x`、`canvas_y`，版本 7 加了 `orgs` 表和项目的 `org_id`，原有项目都归到「个人」，版本 8 加了项目的 `stage`、`stage_at`，原有项目都是开发中、`stage_at` 取创建时间，版本 9 加了 `project_stages` 表，版本 10 让 `projects.stage` 和 `project_stages.stage` 收 `paused`，版本 11 重建 `projects` 加了 `kind`、去掉名称的 `UNIQUE` 换成两个部分唯一索引，并给每个组织建好杂务，组织里已经有叫「杂务」的项目时叫「杂务 2」）。改表结构时在 `migrations` 末尾追加一段迁移，每段迁移和版本号在同一个事务里提交，失败时数据库保持原样。SQLite 改不了 `CHECK` 等约束，要按官方流程重建表：把迁移号加进 `rebuilds`，它在固定的一条连接上关掉外键执行（开着外键删 `projects` 会级联删掉模块和改进点），提交前用 `PRAGMA foreign_key_check` 检查引用，之后重新打开外键。
- 数据文件的版本比程序新时拒绝打开，不覆盖。
- 计划阶段的草案写入 `plans/`；确定后的长期合同同步到本文件。
