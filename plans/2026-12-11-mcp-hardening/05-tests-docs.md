# 05 测试与文档

状态：`[partial]`：已实现，等用户验收（见 [实施报告](./09-implementation-report.md)）

## 集成测试（真实环境，不用 mock）

沿用[原计划](../2026-12-11-mcp/06-tests-docs.md)的做法：真实的 SQLite 数据文件、真实的 `Atlas`、官方 SDK 的客户端、真实的 HTTP 端点和 stdio 转接。测试随各阶段一起写，每个阶段的「成功标准」逐条对应到下面的用例。

### 根目录（`CGO_ENABLED=0 go test -run TestMCP .`）

| 阶段 | 测试 | 覆盖 |
|---|---|---|
| 01 | `TestMCPBridgeSurvivesIdle` | 空闲超时 300 毫秒、保活 100 毫秒：等 1 秒后调用成功；关掉保活：会话被关，下一次调用靠重连成功 |
| 01 | `TestMCPBridgeReconnects` | 服务停掉再用新 token 启动：同一个 stdio 会话的下一次调用成功，收到 `tools/list_changed`；前后两次写入的 `ai_changes.session` 相同 |
| 01 | `TestMCPBridgeRecoversFromStandIn` | 启动时 AI 接入关着 → `get_context` 报「没有打开」→ 打开 → 再调成功，工具列表完整；再关掉 → 回到替代服务，不退出 |
| 01 | `TestMCPBridgeStartsAppLazily` | 程序没运行时 `tools/list` 不启动程序，`tools/call` 启动（用测试编出的假程序记录有没有被启动） |
| 01 | `TestMCPBridgePendingCalls` | 上游断开时挂着的调用收到「请重试」的错误（用一个可控的假上游连接） |
| 02 | `TestMCPUpdateIsAtomic` | `update_item`、`update_project` 后一步失败：数据、`updated_at`、`ai_changes`、广播都没有变化 |
| 02 | `TestMCPMoveIsAtomic` | 同项目移动一条失败，整批不动 |
| 02 | `TestMCPRecordFailureRollsBack` | 记录写不上时业务改动回滚 |
| 02 | `TestMCPChangedAfterCommit` | 每个写工具对每个项目只广播一次；收到广播时去读，「AI 改过」标记已经在 |
| 02 | `TestMCPStatusPartial` | `set_item_status` 部分成功的行为不变 |
| 03 | `TestMCPUnblocked` | `ready`、`unblocked`、`start_next` 三处一致 |
| 03 | `TestMCPListSize` | 200 条的项目：默认页大小、字节数上限、翻页顺序、`limit`；顺带打印各读工具的字节数 |
| 03 | `TestMCPGuideIndex` | `get_guide` 的目录和 `topic: "all"` |
| 03 | `TestMCPEnums` | schema 里的枚举和 `store` 的常量一致；不合法的值被拒；不传可选参数合法 |
| 04 | `TestMCPScope` | 8 个写工具乘以范围内外的矩阵；杂务；直连 HTTP；`cwd` 参数不影响范围；改回 `all` 立即生效 |
| 04 | `TestMCPMine` | 两个对话各自的 `mine`；`linkSession`；接着聊的 `wrap_up`；撤回后不再算 |
| 04 | `TestMCPDuplicates` | 完全相同、`allowDuplicate`、已完成的同名、相近、不同上级、原样重试 |

现有的 `TestMCP*`（18 个）跟着合同的变化改期望：返回字段（`ItemLine`）、页大小、`get_guide` 不带参数的返回、`Instructions` 的文字。每处改动在实施报告里列出。

### `internal/store`

| 测试 | 覆盖 |
|---|---|
| `TestAtomic` | 提交、回滚、`fn` panic 后连接可用、嵌套调用报错 |
| `TestAtomicNeverTouchesPool` | 事务里的 `Store` 调用 `Backend` 用到的每个方法都不碰连接池 |
| `TestOpenUpgradesVersion13` | 迁移 13：原有的行都在，新列为空，索引存在；旧版本拒绝打开结构版本 14 |
| `ai_changes` 的 `agent_session` | 写入、按它筛选、撤回后不算 |

`internal/store` 现有的测试不改就通过（`s.db.` 换 `s.conn()` 不改变行为）。

### 打包后冒烟测试（`smoke_mcp.go`）

在现有 13 项后面加三项，用同一个转接子进程：

1. `reconnected`：把权限设成 `off` 再设回 `full`（服务重启），通过同一个转接再调用一次 `get_context`，成功；
2. `atomic`：`update_item` 同时传备注和不存在的类型，报错后队列里这条没有「AI 改过」标记，备注没变；
3. `deduped`：把前面记过的那一条原样再记一次，返回 `duplicate`，队列里仍然只有一条。

### 前端

- `bun run typecheck && bun run lint && bun test tests`；
- 设置页「写入范围」一行的视觉效果交给用户在真实窗口里看，不截图自验。

## 文档同步（实施完成时）

| 文件 | 改动 |
|---|---|
| `docs/product.md` | 「AI 接入（MCP）」的规则：写入范围、查重、这次对话在做的、Codex 的限制；「已实现的功能」同步 |
| `docs/api.md` | MCP 合同：`ItemLine`、`unblocked`、页大小和 `limit`、`get_guide` 的目录、枚举、`duplicate` 错误码、`allowDuplicate`、`scope` / `writable` / `mine`、请求头 `X-Vibe-Atlas-Bridge`；绑定方法 `SetMCPScope`、`Settings.mcpScope`；文字内容的实际做法 |
| `docs/operations.md` | 排查：转接什么时候重连、什么时候启动程序、替代服务怎么恢复；直连 HTTP 的客户端空闲 30 分钟后要自己重新初始化；冒烟测试新增的三项 |
| `docs/architecture/project-structure.md` | 没有新文件时不改；转接拆出新文件的话补上 |
| `internal/mcp/README.md` | `bridge.go`、`server.go`、`tools_*.go`、`views.go`、`errors.go` 各行的说明；约定里加「写工具整个包在 `Backend.Atomic` 里」「枚举表是唯一出处」 |
| `internal/store/README.md` | `Atomic` 和 `conn()` 的约定（新写的方法不能直接用连接池）；`ai_changes.agent_session`；迁移 13；删掉「记录和业务改动不在同一个事务」 |
| `internal/mcp/guide/*.md`、`guide.go` | 随 01、03、04 改（`TestMCPGuideMatchesTheStore` 保证一致） |
| `README.md` | 「接入 AI」一节补一句写入范围 |
| 原计划 `plans/2026-12-11-mcp/` | `02-tools.md` 里和实际不符的说法（文字摘要、页大小）加注指向本计划；`07-phase-2.md` 第 5 节标明两个候选不做 |
| `plans/README.md`、本计划各文件 | 状态；新增 `09-implementation-report.md`（实际改动、验证结果、偏离、02 的副作用审计结果、03 量出来的字节数、遗留） |
| `CHANGELOG.md` | 发版时写 |

## 验证命令

```bash
bun run generate          # 改了 atlas.go 的绑定方法（SetMCPScope、Settings）以后
bun run typecheck && bun run lint && bun test tests
CGO_ENABLED=0 go vet ./... && CGO_ENABLED=0 go test ./...
GOOS=darwin CGO_ENABLED=0 go vet ./internal/mcp ./internal/store
bun run build             # 然后按 docs/operations.md 跑冒烟测试，务必指定临时数据目录
```

## 成功标准

- 上面的测试全部通过，每个阶段的「成功标准」都有对应的用例；
- 文档里没有和代码不符的说法（`get_guide` 的行为、页大小、错误码数量、记录是否在事务里这几处重点核对）；
- 实施报告写完，`plans/README.md` 的状态改成 `[partial]`（等用户验收）。
