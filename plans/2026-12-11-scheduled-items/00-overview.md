# 改进点定时提醒

状态：`[partial]`：已实现，自动测试与打包冒烟测试通过，等用户在真实窗口验收

## 用户原话

> 我们的 vibe-atlas，我觉得改进点设定开启时间或循环，或许我们还可以和 AI 编程软件的自动化联系起来；但是目前就只是基本的能设定一个定时，然后到时间了，会提示这样子，是一个新的状态，而不是进行中。

已确认的本期边界（2026-12-11）：

1. **新状态语义**：设了定时就进入「定时（`scheduled`）」状态；到点后标为「已到点」并提醒，不自动进入「进行中」。
2. **时间规则**：本期只做**单次定时**；循环与 AI 编程软件自动化留到后续版本，本期在数据结构与触发事件层留好扩展位。
3. **提醒方式**：系统桌面通知（点击直达条目）+ 软件内高亮与右下角提醒卡片，支持「稍后提醒」。
4. **入口范围**：单项目队列 / 详情 / 右键菜单 + 侧栏 / 全部项目的跨项目到点提醒（暂不改快速记录小窗）。

## 目标

为改进点增加第四种状态「定时（`scheduled`）」，让用户给不需要立刻开始、但希望在某个时间点被叫醒的改进点设定单次开启时间；到时间后通过系统通知与软件内提示提醒用户，再由用户手动决定「开始进行」「稍后提醒」或「标为完成」。

## 产品设计

### 状态与视觉

- 取值：`scheduled`，中文名「定时」，图标未到点用 `Clock`、已到点用 `BellRing`，新增亮暗两套语义色 `--scheduled`（冷蓝/青蓝色，与 `doing` 琥珀橙、`done` 绿、`todo` 灰区分）。
- 「已到点」是派生状态：`status === 'scheduled' && scheduledAt > 0 && scheduledAt <= now`。
- 队列分区顺序：`进行中` → `定时` → `待办` → `已完成`。
  - `定时` 分区仅在当前项目有定时条目（或状态筛选选中「定时」）时出现，避免零定时项目多出空区块。
  - `定时` 分区内按 `scheduledAt` 从早到晚排序，已到点的自动排在最前并醒目标记。
  - 一棵树在队列里的分区归属优先级：`doing` > `scheduled` > `todo` > `done`。

### 状态流转规则

- **设为定时（`ScheduleItem`）**：任意非回收站条目设定 `scheduledAt > 0` 后，切为 `scheduled`，清零 `remindedAt`、`doneAt`、`doneWith`；`startedAt` 保留历史或不变。
- **稍后提醒（`SnoozeItem`）**：把 `scheduledAt` 更新为新时间并清零 `remindedAt`，关闭已显示的旧系统通知，到新时间再提醒。
- **手动切换离开 `scheduled`**：
  - 切到 `doing`（含快捷键 `S`）：记录 `startedAt`（若无），清空 `scheduledAt` / `remindedAt`，关闭旧通知。
  - 切到 `todo`（或取消定时）：清空 `scheduledAt` / `remindedAt`，关闭旧通知。
  - 切到 `done`（含快捷键 `D`）：记录 `doneAt`，清空 `scheduledAt` / `remindedAt`，关闭旧通知。
- **进入 `scheduled` 必须带时间**：在详情点击「定时」分段、右键「设置定时…」或拖到「定时」分区时，若条目尚无定时，弹出时间选择器，确认时间后才落库。
- **父子联动**：父改进点标为完成时，未完成的子改进点（含 `scheduled`）照旧随父完成并清定时；父撤回完成时，曾为 `scheduled` 的子改进点退回 `todo`（避免过期定时静默复活）。
- **回收站**：`trash` 表保存 `scheduled_at` / `reminded_at`；删除到回收站时取消对应通知，恢复时原样还原（若已过点，显示为已到点）。

### 定时选择器与交互入口

- **时间选择器（`SchedulePopover`）**：
  - 快捷预设：15 分钟后、1 小时后、今天 18:00（未过时显示）、明天 09:00、下周一 09:00；
  - 自定义日期 + 时间输入：日期用逐天步进，点日期或日历图标，把快捷预设区原地换成自绘月历（两者同一固定高度，弹层不改变大小、不翻转位置；周一开头、早于今天的日子不可选），不用原生 `date` 控件，时间用 24 小时制文本框（容错解析 `18:30` / `1830` / `930` / `9`，↑↓ 调 5 分钟），不用原生 `time` 控件，避免跟随系统区域显示 AM/PM；
  - 已定时条目底部提供「取消定时（退回待办）」。
- **设置入口**：
  - 详情面板：状态分段新增「定时」，定时并入「时间」时间线作为最后一步（未定时显示「设置定时」，已定时显示目标时间、倒计时/已到点状态，以及「改时间 / 开始 / 稍后 / 取消」），不再单独占一行属性；
  - 队列右键菜单：「设置定时…」，已定时时展开「修改定时 / 稍后提醒（15 分钟、1 小时、明天 09:00）/ 取消定时」；
  - 定时行悬停快捷操作：已到点条目行尾提供轻量的「开始」「稍后」按钮。

### 到点提醒与跨项目可见性

- **后台调度器（`scheduler.go`）**：
  - 常驻 goroutine 每 15 秒扫描一次（且定时变更后可立即重算），查找 `status = 'scheduled' AND scheduled_at <= now AND (reminded_at IS NULL OR reminded_at < scheduled_at)` 的条目。
  - 命中后在事务内写 `reminded_at = now`，发送 `mygo.NewNotification` 系统桌面通知并广播 `ItemsDue` 事件。
  - **通知合并**：单次扫描命中 1–3 条时逐条发送（`ID = "item-due-<id>"`）；超过 3 条（如关机后次日开机补提醒）合并为 1 条摘要通知（`ID = "item-due-batch"`）。
  - **点击直达**：监听 `mygo.App.OnNotificationClick`，唤起主窗口并广播 `FocusItem` / `FocusScheduled`，前端自动切组织、切项目、切队列并选中目标条目（批量摘要则跳到「全部项目」的「定时」清单）。
  - **软件内提示**：收到 `ItemsDue` 后，在主窗口右下角展示克制的提醒卡片（类似更新提示），支持「查看」「开始进行」「稍后 15 分钟 / 1 小时」。
- **跨项目可见性**：
  - 侧栏：有已到点条目的项目（含杂务）显示醒目到点图标/角标；顶部「全部项目」入口显示当前组织（及收起窄栏角标）已到点总数。
  - 全部项目页：`ProgressBody` 进度环与统计格扩为 4 格（进行中 / 定时 / 待办 / 完成）；「定时」格在有已到点条目时显示到点计数；选中「定时」清单按时间先后/项目展示，已到点高亮并支持行内「开始 / 稍后」。
  - 项目总览：`Totals`、`Modules`、`Types` 的 `Counts` 纳入 `scheduled`；项目存在定时条目时展示「定时」小卡片。

## 数据与接口

### 数据库迁移 11（结构版本 12）

- `items` 表因 `status CHECK` 约束需要新增 `'scheduled'`，按现有 `rebuilds` 机制（同迁移 9、10）在关外键事务中重建：
  - `status CHECK (status IN ('todo', 'doing', 'scheduled', 'done'))`
  - 新增列：`scheduled_at INTEGER`、`reminded_at INTEGER`
  - 重建原有索引，并新增部分索引 `CREATE INDEX items_by_scheduled ON items (scheduled_at) WHERE status = 'scheduled'`
- `trash` 表追加列：`scheduled_at INTEGER`、`reminded_at INTEGER`。
- 升级前校验 `PRAGMA foreign_key_check`，确保父子、前置、画布坐标、回收站数据无损。

### 后端模型与绑定（`internal/store` + `atlas.go`）

- `store.StatusScheduled ItemStatus = "scheduled"`
- `store.Item` 新增 `ScheduledAt int64`、`RemindedAt int64`
- `store.Counts` 新增 `Scheduled int`
- 新增只读结构 `store.DueItem`（`Item` + `ProjectName` + `OrgID` + `OrgName`）
- `Atlas` 绑定方法：
  - `ScheduleItem(id int64, at int64) (store.Item, error)`
  - `SnoozeItem(id int64, at int64) (store.Item, error)`
  - `UnscheduleItem(id int64) (store.Item, error)`
  - `DueItems() ([]store.DueItem, error)`（返回全组织所有已到点条目，供侧栏/全部项目/提醒使用）
- MyGo 事件：
  - `ItemsDue = mygo.NewEvent[[]store.DueItem]("itemsDue")`
  - `FocusDue = mygo.NewEvent[FocusTarget]("focusDue")`（点击系统通知后定位）

## 后续扩展预留（本期不做）

- **循环定时**：下一版可在 `items` 或独立 `item_schedules` 表增加 `recurrence`（每天 / 工作日 / 每周 / 每月），完成本次或跳过时计算下一个 `scheduled_at` 并清零 `reminded_at`。
- **AI 编程软件自动化**：调度器到点后的动作出口已收口在 `scheduler.go`，未来可按条目配置的可选触发器（如打开指定会话 / 触发外部 CLI 或工作流）扩展，不影响核心状态机。

## 不变量

- **人工驱动**：到时间只提醒、不自动切为 `doing`，也不自动向外部 AI 软件发送提示词。
- **启动与记录速度**：调度器后台异步启动，不阻塞窗口显示和快速记录小窗。
- **跨平台**：桌面通知统一通过 `mygo.NewNotification` 和 `mygo.App.OnNotificationClick`，不写死 Windows 专用 API。
- **冒烟测试隔离**：`smokeReport != ""` 时不发真实系统通知。
- **数据安全**：迁移 11 失败完整回滚；旧版本拒绝打开结构版本 12 数据文件。

## 实施清单

1. **存储层 & 迁移**：`internal/store/store.go`（迁移 11、`rebuilds[11]`）、`items.go`、`projects.go`、`overview.go`、`trash.go`、升级与状态流转单测。
2. **调度器 & 桌面通知**：新增 `scheduler.go`（轮询、去重、补提醒、通知点击路由、取消通知）、`app.go` 接入、`atlas.go` 新增绑定方法与事件，运行 `bun run generate` 更新 `src/mygo.ts`。
3. **前端状态与主题**：`src/index.css`（`--scheduled` 亮暗配色）、`src/lib/labels.ts`、`src/lib/tree.ts`、`src/lib/time.ts`（未来时间格式化如「3 小时后 / 明天 09:00」）、`src/state/atlas.ts`（`dueItems`、定时操作、事件监听）。
4. **队列与详情 UI**：新增 `src/components/app/schedule-popover.tsx` 与 `due-toast.tsx`；更新 `item-detail.tsx`、`selection-detail.tsx`、`queue.tsx`、`project-header.tsx`、`item-marks.tsx`、`immersive-note.tsx`。
5. **跨项目与其余视图**：更新 `sidebar.tsx`、`board-items.tsx`、`overview.tsx`、`projects-board.tsx`、`command-palette.tsx`、`trash.tsx`、`help-dialog.tsx`、`main-app.tsx`。
6. **测试与文档**：补齐 Go 单测、前端类型/Lint、打包冒烟测试；同步更新 `docs/product.md`、`docs/backlog.md`（记入「循环定时」和「对接 AI 自动化触发」）、`internal/store/README.md`、`plans/README.md`。

## 验收标准

- 自动验证：`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./...`、`bun run typecheck`、`bun run lint`、`bun run build` 及带临时数据目录的打包冒烟测试全部通过。
- 真实窗口验收：
  1. 给一条改进点设 1 分钟后的定时 → 进入「定时」分区，详情与列表显示倒计时；
  2. 藏起主窗口到托盘，到点后收到系统桌面通知；点击通知能唤起主窗口并定位到该条改进点；
  3. 到点条目在队列、侧栏项目行和「全部项目」中均显示已到点高亮，状态仍为「定时」而非「进行中」；
  4. 点击「稍后提醒」后移到新时间，到新时间再次提醒；点击「开始进行」或「完成」后清除定时并切入对应分区；
  5. 删除定时条目进回收站再恢复，定时信息完整保留。

## 回滚说明

迁移 11 会将 SQLite `user_version` 升至 12；如需回退到旧版本程序，需还原升级前备份的数据文件。代码回滚按本次变更 commit 直接 `git revert` 即可。
