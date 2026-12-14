# internal/store — 数据层

Vibe Atlas 的全部数据读写：一个 SQLite 文件，纯 Go 驱动 `modernc.org/sqlite`（不需要 cgo）。只被根目录的 `atlas.go` 调用，不依赖 MyGo。

## 文件

| 文件 | 内容 |
|---|---|
| `store.go` | 打开数据库、连接参数、表结构和迁移、设置的读写、面向用户的错误类型；`Atomic`（在一个事务里调用多个方法）和 `conn()`；`FreeBytes`（空页占的字节）、`Compact`（`VACUUM` 后清空 WAL） |
| `orgs.go` | 组织：`Orgs`、`CreateOrg`（同时建好它的杂务）、`EditOrg`、`DeleteOrg`（项目移到「个人」，杂务并进「个人」的杂务，「个人」不能删）、`SetProjectOrg`（移到另一个组织的最后，杂务不能移）；`PersonalOrg` 是「个人」的 id |
| `projects.go` | 项目：增删改、排序、绑定文件夹；新建时放进 `ProjectDraft.OrgID` 的组织；名称跨组织唯一，重名在别的组织时提示写出组织名；`Kind` 区分项目和组织的杂务（`KindChores`，默认名 `ChoresName`「杂务」）：杂务的名字只和本组织的项目比较，不能删除、切阶段、绑文件夹，排序时忽略；`AddProject` / `EditProject` 一次改名称、文件夹、图标和阶段（名称为空时用文件夹名；新建默认立项中，编辑时阶段为空不改），`SetProjectIcon`、`SetProjectDetectedIcon`、`SetProjectStage`（阶段变了才记时间并追加阶段历程）、`StageHistory` |
| `modules.go` | 模块：增删改、排序、`SetModuleIcon`；删除时改进点变未分类 |
| `icons.go` | 图标取值的校验（`checkIcon`、`checkDetected`） |
| `items.go` | 改进点：新增（可带初始状态，进行中 / 完成时记下开始 / 完成时间，定时需带 `scheduledAt`）、修改各字段、状态切换和时间记录（父改进点完成时带着子孙完成并清定时、撤回时只撤回带着完成的）；子改进点的移动（`MoveItem`）、合并（`MergeItems`）、自动标题、子孙查询；移到其他项目（带子孙）、删除（子改进点上移）；多条一起改类型、改模块、移到其他项目、删除（`SetItemsType`、`SetItemsModule`、`MoveItemsToProject`、`DeleteItems`，一个事务，失败时整组不改） |
| `schedule.go` | 定时提醒：`ScheduleItem`、`ScheduleItems`（循环的保留规则）、`ScheduleItemRepeat`、`ScheduleItemsRepeat`（设或清循环规则）、`SnoozeItem`、`UnscheduleItem`（同时结束循环）、`DueItems`（全组织所有已到点条目）和 `ClaimDueItems`（事务内原子领取到期未提醒条目并写 `reminded_at`）；循环的每一轮：完成一轮（`SetItemStatus` 设为完成时走 `completeRoundIn`，到了结束条件就真正完成）、`UndoRound`、`ItemRounds`（含当前规则算的轮数） |
| `repeat.go` | 循环规则 `Repeat`（每 N 小时 / 天 / 周 / 月，时段、工作日、星期几、几号 / 最后一天 / 第几个周几，`UNTIL`、`COUNT`、按完成时间算）：`ParseRepeat` 读 RRULE 子集、简写（`every:2w:1,4@09:00 count:10`，见 `RepeatHelp`）和 0.14.0 写法，省略的部分取自给定时间；`String` 存成带 `DTSTART` 的 RRULE 子集、`Label` 中文说明、`Next` 按日程的下一次（31 号在小月取月末）、`NextAfterDone`、`First`、`After` |
| `links.go` | deeplink 格式检查；本地路径和 `file:` 链接互转 |
| `deps.go` | 前置：`Deps`、`AddDep`（同项目、非自身、非上下级、不绕圈，重复时原样返回）、`RemoveDep`；回收站存取前置用的 `depsOfIn`、`restoreDepsIn`（另一条也在回收站时转交给它的条目） |
| `canvas.go` | 流程图上的位置：`Canvas`、`SetCanvas`（不属于这个项目的跳过）、`ClearCanvas` |
| `overview.go` | 项目总览的汇总，包括「可以开始」（`Ready`）和阶段历程（`Stages`） |
| `activity.go` | 「全部项目」用的 `ProjectActivity`：组织里每个项目最近一次改动的时间和某个时间以来的完成时间；`OrgItems`：组织里所有项目的改进点（不带备注） |
| `search.go` | 命令面板的搜索：`AllItems`（所有组织所有项目的改进点，不带备注）、`SearchNotes`（备注里每个词都出现的改进点，ASCII 不分大小写，按最近改动排，最多 30 条，带命中处前后的片段） |
| `trash.go` | 回收站：`TrashItems`（移进回收站，子改进点上移，连同前置和流程图位置，返回批次号）、`RestoreTrash` / `RestoreBatch`（按删除的逆序放回原来的上级和位置，当时上移的子改进点放回它下面）、`PurgeTrash`、`EmptyTrash`、`PurgeTrashBefore`、`Trash`、`TrashCount`。新改进点的 id 由 `items.go` 的 `newItemID` 分配，跳过回收站里的 id |
| `ai_changes.go` | AI 通过 MCP 做的改动（表 `ai_changes`，`agent_session` 记 AI 软件的对话链接）：`RecordAIChange`、`AIChangeCount`、`PurgeAIChangesBefore`；`Item.AIChange` / `Project.AIChange` 是「最后一次改动是 AI 做的」时那条记录（记录的 `at` 等于对象当前的 `updated_at`，用户再改一次就不再命中）；`WriteItemNote` / `WriteProjectDescription`：追加或替换，可带 `expected`（版本号，即读到的 `updated_at`），不一致时返回 `*ConflictError`，比较和写入在一个事务里；`CreateItems`：一批改进点（可以指向本批前面的一条作上级，可以按名称找或新建模块）在一个事务里建好，任何一条失败整批不建、模块也不建。记录由 `internal/mcp` 在 `Atomic` 里和业务改动一起写入，记录写不上整次回滚 |
| `ai_undo.go` | AI 改动记录和撤回：`AIChanges(filter)` 列出（带项目名、对象现在的标题、是否还在，可按会话或 AI 软件的对话筛）；`SessionChanges` 取一次连接里还没撤回的；`UndoAIChanges(ids, force)` 按最后的先撤在一个事务里撤回，每条用一个 SAVEPOINT，整条成或整条不成。冲突（对象的 `updated_at` 不等于记录的 `at`，移动则看位置）不带 `force` 时整批不做、返回冲突；撤回不了的（对象不在、模块里已有改进点、已撤回）跳过并说明原因。撤回后对象的 `updated_at` 放回 `prev_at`，同一次会话里前一处改动就又对得上，可以接着撤；强制撤回时记成现在 |
| `texts.go` | `TextsWith`：找出包含某段文字的备注（包括回收站里的）、项目说明和项目、模块、组织的图标（清理没人引用的图片和附件时用） |
| `*_test.go` | 集成测试，每个测试用一个新的真实数据库文件；`tree_test.go` 测子改进点和版本 1 → 2 的升级，`carry_test.go` 测带着完成、撤回和版本 2 → 3 的升级，`batch_test.go` 测多条一起修改，`trash_test.go` 测回收站和版本 3 → 4 的升级，`icons_test.go` 测图标、从文件夹新建 / 编辑项目和版本 4 → 5 的升级，`deps_test.go` 测前置（建立与拒绝、回收站往返和转交、移到其他项目、总览「可以开始」）、流程图位置和版本 5 → 6 的升级，`orgs_test.go` 测组织（增改删、项目移到别的组织、跨组织重名的提示、删除时项目回到「个人」、组织图标算作图片引用）和版本 6 → 7 的升级，`chores_test.go` 测杂务（每个组织一个、名称规则、拒绝的操作、删除组织时合并进「个人」的杂务）和版本 10 → 11 的升级，`schedule_test.go` 测定时状态流转、原子领取与稍后提醒、回收站/父子联动和版本 11 → 12 的升级，`ai_changes_test.go` 测 AI 改动的记录和标记、备注与项目说明的追加 / 替换 / 冲突、整批新建和版本 12 → 13 的升级，`atomic_test.go` 测 `Atomic`（提交、出错和 panic 回滚、嵌套）、事务里的方法不碰连接池、按对话列改动和版本 13 → 14 的升级，`repeat_test.go` 测循环规则的读写和下一次（各单位和细项、时段跨午夜、月末、第几个周几、结束条件、按完成时间算）、完成一轮（提前 / 推迟 / 开始过）、最后一轮真正完成与撤销、轮数只算当前规则、撤销一轮、改回待办和取消定时结束循环、父子不连带、回收站往返、版本 14 → 15 的升级和 0.14.0 规则的改写，`ai_undo_test.go` 测按会话依次撤回、冲突时不动与强制撤回、改动记录里的图片算作引用（每种工具的撤回在根目录 `mcp_undo_test.go` 里走真实工具测） |

## 约定

- 规则不满足时返回 `*Error`，信息是写给用户看的中文，前端原样显示；找不到记录时返回 `ErrNotFound`。
- 多步修改放在一个事务里（`inTx`）。
- 跨方法的事务用 `Atomic(fn)`：`fn` 拿到的 `*Store` 只有这个事务，所有方法照常调用，`inTx` 在里面变成 SAVEPOINT，出错或 panic 整个回滚；不能在里面再调 `Atomic`。所以方法里读写一律用 `s.conn()`，不要直接用 `s.db`：连接只有一条，事务里碰连接池会一直等下去（`TestAtomicNeverTouchesPool` 会检查常用的方法）。
- 时间用毫秒；测试通过 `SetClock` 换成假时钟。
- 改表结构：在 `store.go` 的 `migrations` 末尾追加一段，`schemaVersion` 加一，并补测试。要重建表（例如改 `CHECK`）时把迁移号加进 `rebuilds`，在外键关着时执行，测试里核对每张表的列、行数、索引和级联删除（见 `TestOpenUpgradesVersion9`、`TestOpenUpgradesVersion10`）。

## 测试

```bash
CGO_ENABLED=0 go test ./internal/store
```

`TestKilledProcessKeepsData` 会启动一个写数据的子进程并强制结束它，再检查数据还在。
