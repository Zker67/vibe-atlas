# 02 一次工具调用一个事务

状态：`[partial]`：已实现，等用户验收（见 [实施报告](./09-implementation-report.md)）

## 目标

「AI 的每次改动都要留痕」从尽力而为变成硬保证：一次写工具调用里的所有改动和它们的记录在同一个事务里，要么都成，要么都不成。

## 现状

| 问题 | 位置 | 后果 |
|---|---|---|
| `update_item` 按「备注 → 标题 → 类型 → 模块 → 链接」逐个提交，全部成功后才记录 | `internal/mcp/tools_write.go:319-366` | 同时传备注和一个写错的类型：备注已追加，类型报错返回；这次改动没有记录、没有「AI 改过」标记、不能撤回；AI 修正后重试，备注被追加两遍 |
| `update_project` 同样逐个提交 | `tools_write.go:502-529` | 说明已追加，改名因重名失败：同上 |
| 同项目内的 `move_items` 逐条移动 | `tools_write.go:671-688` | 第 3 条失败时前 2 条已经移走，返回的是错误 |
| `record` 吞掉错误 | `tools_write.go:26-29` | 记录没写上时没有任何提示 |
| `create_items` 顺带新建的模块没有记录 | `tools_write.go:234-246` | 撤回这次新建后，模块留着 |
| 记录写入后要再广播一次 | `mcp_host.go:186-201` | 界面先取到了没有标记的数据，靠第二次广播补 |
| `inTx` 在 `fn` panic 时不回滚 | `internal/store/store.go:537-547` | 数据库只有一个连接（`SetMaxOpenConns(1)`），事务泄漏会卡死整个程序。事务变长后这个风险变大 |

原计划评估过把记录放进业务事务，因为「给每个方法加参数改动面太大」放弃了（[实施报告](../2026-12-11-mcp/09-implementation-report.md#偏离计划的地方-1)第 2 条）。这里换一个不用给每个方法加参数的做法。

## 做法

### 1. `store`：可嵌套的事务

- 新增 `func (s *Store) Atomic(fn func(tx *Store) error) error`：开一个事务，造一个绑定了这个事务的 `Store`（下面叫事务里的 `Store`）交给 `fn`；`fn` 返回错误就整个回滚；
- 事务里的 `Store`：
  - `inTx(fn)` 不再开新事务，直接用外层的事务调用 `fn`；
  - 不带连接池（`db` 为空）。所有直接用 `s.db.` 的地方（非测试代码约 31 处，分布在 13 个文件）改成 `s.conn()`：平时返回连接池，事务里返回事务。漏改的地方在事务里会空指针报错，测试里立刻暴露，不会悄悄卡死；
  - `Atomic` 不能嵌套调用，嵌套时报错；
- `inTx` 加 `defer`：`fn` panic 时也回滚，再把 panic 抛出去。`Atomic` 复用它；
- 现有方法的签名和单独调用时的行为都不变。

### 2. `Atlas`：事务视图

`Atlas` 的方法除了调用 `store`，还做三种副作用：广播 `changed`、关掉通知（`dismissNotifications`）、唤醒调度（`wakeScheduler`）。事务里这些都要等提交之后再做。

- 新增 `func (a *Atlas) atomic(fn func(tx *Atlas) error) error`：
  - 在 `db.Atomic` 里造一个新的 `Atlas`（事务视图）：`db` 是事务里的 `Store`，带一个「待办副作用」清单，并指回原来的 `Atlas`；
  - 事务视图上，`changed`、`changedAll`、`dismissNotifications`、`wakeScheduler` 只往清单里记；`isEditing` 转给原来的 `Atlas`（编辑状态在内存里，不属于事务）；
  - 提交成功后，由原来的 `Atlas` 把清单里的副作用去重后执行一遍；回滚时清单直接丢掉；
- 事务视图是新造的结构体，不复制原来 `Atlas` 里的锁；
- `Backend` 接口新增 `Atomic(fn func(Backend) error) error`，`mcpBackend` 用上面的 `atomic` 实现，`fn` 拿到的是包着事务视图的 `mcpBackend`。

**先做的审计**：逐个看 `Backend` 里 18 个写方法在 `Atlas` 层做了什么，除上面三种之外还有没有别的副作用（比如记在 `Atlas` 字段里的状态）。有的话逐个决定：能延后的并进清单，不能回滚的移到事务外。审计结果写进实施报告。

### 3. 工具：整个调用包进一个 `Atomic`

| 工具 | 事务的范围 | 行为变化 |
|---|---|---|
| `create_items` | 查重（[04](./04-scope-ownership-dedup.md)）、新建、每条的记录、顺带新建的模块的记录 | 新建的模块也有记录，撤回时一起处理 |
| `update_item` | 读、版本检查、各字段的写入、一条记录 | 任何一步失败，全部不改 |
| `update_project` | 同上 | 同上 |
| `set_item_status` | **每个 id 一个事务**：读、改、记录 | 保留现在「部分成功，失败的列在 `failed` 里」的行为 |
| `create_module` / `link_items` | 改动加记录 | 无 |
| `move_items` | 整批一个事务 | 同项目内移动从「前几条已移走」变成「一条失败整批不动」，写进工具描述 |
| `trash_items` | 读原值、进回收站、每条的记录 | 无 |

事务外做的事：

- 「用户正在编辑」的检查放在事务前（查的是内存）；
- `images` 存图片文件（`SaveImageFile`）放在事务前。事务回滚后多出来的图片没有任何备注引用，由现有的每小时清理任务回收；
- `linkSession` 读本机的对话列表（`sessionLink`）放在事务前。

`record` 改成返回错误：记录写不上，整个调用失败并回滚。记录里的 `at` 在事务里取对象最新的 `updated_at`，和现在一样。

### 4. 去掉补发的广播

`mcpBackend.RecordAIChange` 里为了补标记而多发的 `changed` 删掉：记录和改动一起提交后，只在提交后广播一次，界面第一次取到的数据就带着标记。

## 涉及文件

| 文件 | 改动 |
|---|---|
| `internal/store/store.go` | `Atomic`、`conn()`、`inTx` 的嵌套和 panic 回滚 |
| `internal/store/*.go`（13 个文件，约 31 处） | `s.db.` 换成 `s.conn()` |
| `atlas.go` | `atomic`、事务视图、四个副作用函数认清单 |
| `mcp_host.go` | `mcpBackend.Atomic`；`RecordAIChange` 去掉补发 |
| `internal/mcp/backend.go` | `Backend.Atomic` |
| `internal/mcp/tools_write.go` | 8 个写工具包进事务；`record` 返回错误 |
| `internal/store/README.md` | 删掉「记录和业务改动不在同一个事务」的说明，换成 `Atomic` 的约定 |

## 成功标准

- `update_item` 同时传备注和不存在的类型：返回错误；这条的备注、`updated_at` 都没变；`ai_changes` 没有新行；没有广播 `changed`；
- `update_project` 同时传说明和已被占用的名称：同上；
- 同项目内 `move_items` 第 3 条不合法：前 2 条的位置没变；
- 让 `RecordAIChange` 失败（测试里传一个不认识的 `target`）：业务改动也回滚；
- `set_item_status` 传 3 个 id、其中 1 个不存在：另外 2 个改成功并各有记录，`failed` 里有 1 个；
- 每个写工具成功时，`changed` 对每个受影响的项目只广播一次，并且在提交之后（收到广播时去读，标记已经在）；
- `fn` 里 panic：事务回滚，之后别的读写照常（连接没有被占住）；
- 事务里的 `Store` 调用每一个导出的方法都不会碰连接池（用一个测试遍历 `Backend` 用到的方法）；
- `internal/store` 现有的全部测试不改就通过。

## 失败分支和回滚点

- 审计发现某个 `Atlas` 方法的副作用既不能延后也不能挪到事务外：这个工具暂时保持原来的写法，在实施报告里写明，其他工具照常进事务；
- `s.db.` 换 `s.conn()` 是机械改动，单独一个提交；`Atomic` 和工具改造是第二个提交。出问题时可以只回滚第二个；
- 事务变长导致界面卡顿（快速记录时正好有一个 50 条的批量写）：先量，超过 100 毫秒就把 `create_items` 的批量上限从 50 降下来。

## 待实施时确认

- `modernc.org/sqlite` 在单连接下，`sql.Tx` 上的 `Query` 没读完就执行 `Exec` 会不会出问题（现有的 `inTx` 代码已经在这样用，按现有写法即可）；
- 撤回（`UndoAIChanges`）本来就是一个事务，这次不动；确认 `s.conn()` 的替换没有改变它的行为（`internal/store/ai_undo_test.go` 不改就通过）。
