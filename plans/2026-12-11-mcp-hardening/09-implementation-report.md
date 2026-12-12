# 09 实施报告

日期：2026-12-11　状态：`[partial]`：01～05 都已实现，自动测试和打包冒烟测试通过，等用户验收；还没有提交、推送、发版

## 实际改动

| 阶段 | 文件 | 内容 |
|---|---|---|
| 01 连接 | `internal/mcp/bridge.go`（重写）、`http.go`、`server.go` | 转接两侧分开：AI 软件那侧的 stdio 一直不断，程序那侧按需连。每次调用前看一次 `mcp.json`，连得上就连 HTTP 端点，连不上就用本进程里的替代服务（`NewStandIn`）；换连接时（旧协议）重放 AI 软件的 `initialize` 和 `notifications/initialized`，正在等回复的 `subscriptions/listen` 重发，其余等着的调用回「Vibe Atlas 刚刚重启或断开」，再发工具 / 提示词 / 资源三个 `list_changed`。请求确实没送到（`notTaken`：连不上、401、404）才重发一次。旧协议每 5 分钟 `ping` 保住会话。只有 `tools/call`、`prompts/get` 会启动程序。转接带新的请求头 `X-Vibe-Atlas-Bridge`（启动时随机的 id），服务端用它作会话 id，程序重启后改动仍是一组。`Bridge.KeepAlive`、`Bridge.StartWait`、`Host.SessionTimeout` 做成字段，测试里调短 |
| 02 事务 | `internal/store/store.go` 和其余 13 个数据层文件、`atlas.go`、`mcp_host.go`、`internal/mcp/backend.go`、`tools_write.go` | `store.Atomic(fn)`：`fn` 拿到只有这个事务的 `*Store`，方法照常调用，`inTx` 在里面变成 SAVEPOINT，出错或 panic 整个回滚，嵌套 `Atomic` 报错；所有方法读写改走 `s.conn()`。`Atlas.atomic`：事务视图上 `changed`、`dismissNotifications`、`wakeScheduler` 只记下来，提交后按项目去重再发。`Backend.Atomic`；`RecordAIChange` 在事务外调用直接报错。8 个写工具从读数据、检查到改和记录整个包在 `call.atomic` 里，`set_item_status` 每条一个事务；`move_items` 整批一个事务 |
| 03 读合同 | `internal/mcp/views.go`、`tools_read.go`、`resolve.go`、`prompts.go`、`guide.go`、`server.go`、`guide/*.md` | 列表用精简的 `ItemLine`；`get_project` 加 `unblocked`（没被前置挡住的待办，「可以开始」的标 `ready`），各块最多 30 条并带总数；`get_context` 进行中最多 50、已到点最多 30，带总数；`list_items` 默认 80 条、`limit` 最多 200；`get_guide` 不带主题给目录、`all` 给全部，`Instructions` 改成按需读；状态、类型、阶段、`noteMode`、`descriptionMode`、`place`、主题进 schema 的 `enum`（`server.go` 的枚举表）；`start_next` 用 `unblocked`，★ 标「可以开始」 |
| 04 范围、归属、查重 | `internal/mcp/tier.go`、`errors.go`、`server.go`、`tools_*.go`、`prompts.go`、`internal/store/ai_changes.go`、`ai_undo.go`、`store.go`、`mcp_host.go`、`atlas.go`、`src/components/app/settings-ai.tsx`、`ai-changes.tsx`、`src/mygo.ts`（生成） | 写入范围 `Scope`（`all` / `folder`），设置 `mcpScope`、绑定方法 `SetMCPScope`，设置页「写入范围」卡片；`mayWrite` 按转接带来的工作目录放行那个项目和它所在组织的杂务，不允许时 `permission_denied` 附 `scope` / `target` / `matched`。迁移 13（结构版本 14）给 `ai_changes` 加 `agent_session` 和部分索引；`AIChangeFilter.agentSession`、`AIChangeEntry.agentSession`；`get_context` 的 `mine`、`wrap_up` 按对话分开。`create_items` 查重：`duplicate` 错误码、`allowDuplicate`、`similar` |
| 05 测试和文档 | 见下面 | 新测试、冒烟测试三项、文档同步 |

### 新增和改动的测试

| 文件 | 用例 |
|---|---|
| `mcp_bridge_test.go`（新） | `TestMCPBridgeSurvivesIdle`（服务端空闲超时调到 300 毫秒：有 `ping` 时会话保住、没有时下一次调用自己重连并通知）、`TestMCPBridgeReconnects`（旧协议和新协议各一次：程序换 token 重开后接着用，前后两次改动是一组，按会话撤回能一起撤）、`TestMCPBridgeRecoversFromStandIn`（关着时替代服务列出 15 个工具并说明原因、`get_guide` 照常；打开后下一次调用直接成功并通知；再关又回到替代服务，转接不退出）、`TestMCPBridgeStartsAppLazily`（用测试程序假扮 Vibe Atlas：列工具、列提示词不启动，调用才用 `--background` 启动）、`TestMCPBridgePendingCalls`（调用已到程序时程序断开：收到「刚刚重启或断开」，不重发） |
| `mcp_atomic_test.go`（新） | `TestMCPUpdateIsAtomic`（`update_item`、`update_project` 后面的步骤失败，前面的不留、不记录、不通知窗口）、`TestMCPMoveIsAtomic`、`TestMCPRecordFailureRollsBack`（记录写不上时 4 个写工具都整次回滚；事务外记录被拒）、`TestMCPStatusPartial`、`TestMCPChangedAfterCommit`（8 个写工具都在记录提交后才通知窗口，每个项目一次） |
| `mcp_contract_test.go`（新） | `TestMCPUnblocked`（只有普通待办的项目：「可以开始」为空，`unblocked` 和 `start_next` 都列出全部待办；有前置的项目：「可以开始」只有前置都完成的，还被挡着的不在 `unblocked` 里，`start_next` 把「可以开始」的标 ★ 排在前面）、`TestMCPListSize`（200 条的项目量各工具的返回大小，见下表）、`TestMCPGuideIndex`、`TestMCPEnums`（12 个枚举参数的 schema 和 `store` 的常量一致，可空的带 `null`；写错的值在进处理函数前被拒、错误里有可选值、不留记录；不填照常） |
| `mcp_scope_test.go`（新） | `TestMCPScope`（每个写工具都守范围、范围外被拒并说明、同组织的杂务放行、AI 在 `get_context` 里传别的目录不会放宽、没绑定项目的文件夹和直连 HTTP 什么都不能改但能读、换回全部项目马上放开）、`TestMCPMine`（两个对话各自的 `mine` 排在前面、链接过的算、撤回之后不算、隔天经新的转接接着聊时 `wrap_up` 仍有之前的改动并分开列）、`TestMCPDuplicates`（不分大小写、空格和结尾标点的同标题整批拒绝并给出已有的那条、批内重复、`allowDuplicate`、换个上级、和已完成的同名都能建、相近的进 `similar`、同一次调用重发被拒） |
| `internal/store/atomic_test.go`（新） | `TestAtomic`（提交、出错回滚、SAVEPOINT 失败后事务继续、panic 回滚后连接还能用、嵌套报错）、`TestAtomicNeverTouchesPool`（事务里的 `*Store` 没有连接池，约 34 个 `Backend` 用到的方法都能调用）、`TestOpenUpgradesVersion13`、`TestAIChangesOfAConversation` |
| 改动的旧测试 | `mcp_test.go`：写错的枚举值现在由 SDK 在进处理函数前拒绝，期望改成「does not equal any of」；`get_guide` 全文改用主题 `all`；替代服务的说明。`internal/store/ai_changes_test.go`、`projects_test.go`：结构版本和新列、新索引 |
| `smoke_mcp.go` | 新增三项：`atomic`（`update_item` 追加备注同时换一个不存在的模块，整次被拒、备注不变、标记还是新建时的）、`deduped`（同样的 `create_items` 再来一次返回 `duplicate`，项目里还是一条）、`reconnected`（另起一个讲旧协议 2025-11-25 的转接，页面把权限关了再开后 `get_context` 照样能用） |

### 文档

`docs/product.md`（规则：写入范围、全做或全不做、查重、这次对话在做的、启动时机、不用重开对话；已实现的功能）、`docs/api.md`（MCP 合同、`setMCPScope`、`Settings.mcpScope`、`AIChangeFilter` / `AIChangeEntry` 的 `agentSession`、`ai_changes.agent_session`、结构版本 14）、`docs/operations.md`（写入范围、会话、排查五条、冒烟三项）、`docs/architecture/project-structure.md`（`SetMCPScope`）、`README.md`、`internal/mcp/README.md`、`internal/store/README.md`、`internal/mcp/guide/*.md` 和 `guide.go`；原计划 `02-tools.md` 两处加注、`07-phase-2.md` 第 5 节标明不做。

## 验证结果

| 检查 | 结果 |
|---|---|
| `bun run generate` | 通过，`src/mygo.ts` 多了 `setMCPScope`、`Scope`、`Settings.mcpScope`、`agentSession` |
| `bun run typecheck`、`bun run lint` | 通过 |
| `bun test tests` | 78 个通过 |
| `CGO_ENABLED=0 go vet ./...`；`GOOS=darwin CGO_ENABLED=0 go vet ./internal/mcp ./internal/store` | 通过 |
| `CGO_ENABLED=0 go test -count=1 ./...` | 全部通过（根目录约 24 秒，`internal/sessions`、`internal/store`） |
| `bun run build` + 打包后冒烟测试（临时数据目录，跑完删除） | 退出码 0，`"ok": true`；`mcp` 一节 16 项全部通过，含新增的 `atomic`、`deduped`、`reconnected`。日志里有两条预期内的提示：全局快捷键被本机正在运行的安装版占着、本地打包没有签名所以更新被拒 |

**第 1 条的复现**：评审只读了源码。`TestMCPBridgeSurvivesIdle` 把服务端的空闲超时调到 300 毫秒：关掉保活（`KeepAlive: -1`）时，空闲之后的那次调用碰到的是已经关掉的会话，旧代码在这里转接退出；现在转接重连后调用成功，并给 AI 软件发了 `list_changed`。打开保活时会话没断。所以保活和重连都做了。

**没有自测的**：

- 程序没在运行时由真实的转接启动打包出的程序：本机正在运行的安装版占着单实例锁。自动测试用测试程序假扮 Vibe Atlas，验证了「列工具不启动、调用才启动」和启动参数。
- 真实的 Claude Code / Codex 里的表现（尤其收到 `list_changed` 之后工具目录刷不刷新）：留给用户验收。
- 设置页「写入范围」卡片的样子：按约定交给用户在真实窗口里看。

## 02 的副作用审计

逐个看了 `Backend` 用到的 `Atlas` 写方法。除了数据库，它们碰到的只有四样：`changed` / `changedAll`（通知窗口）、`dismissNotifications`（撤掉系统通知）、`wakeScheduler`（叫醒定时提醒）。这四样在事务视图上都只记下来，提交后再做，回滚时丢掉。`isEditing` 只读内存里的编辑状态，事务视图转给原来的 `Atlas`。`lastMerge`（撤销合并用的）只在 `MergeItems` / `UnmergeItems` / 换数据库时改，都不在 `Backend` 里。没有发现要移到事务外的副作用。

## 03 量出来的大小

`TestMCPListSize` 用 200 条改进点的项目（15～30 字的中文标题、4 个模块、三层子改进点、一部分前置、五分之一有备注和链接，有进行中、完成和定时的）量，单位是字节；「结构化」是 `structuredContent`，「整个」是整个工具结果（结构化加同样内容的文本）：

| 调用 | 结构化 | 整个 |
|---|---|---|
| `get_context` | 4,661 | 10,083 |
| `get_project` | 14,078 | 30,205 |
| `list_items`（默认 80 条） | 13,329 | 28,585 |
| `list_items`（`limit: 200`） | 33,043 | 70,603 |
| `search`（「卡」） | 6,343 | 13,683 |
| `get_guide`（目录） | 1,017 | 2,239 |
| `get_guide`（`all`） | 11,940 | 24,269 |

同样的 200 条用原来的 `ItemView` 列出来是 55,994 字节（80 条 22,920 字节），`ItemLine` 每条小了约 42%。默认一页 80 条整个结果不到 30 KB；`limit: 200` 约 70 KB，留给确实要一次看完的时候。文本内容保持 SDK 的默认做法（同一份 JSON），没有另写摘要：不认 `structuredContent` 的客户端也能拿到全部数据。

## 偏离计划的地方

1. **替代服务列出全部工具**：计划写替代服务只列 `get_context`。实际照「完全」档列出全部工具、提示词和说明，调用时（`get_guide` 除外）说明原因。原因：Claude Code 收到 `tools/list_changed` 后不刷新延迟加载的工具目录（issue #66084，2.1.165 仍能复现），只列一个的话，用户打开 AI 接入后 AI 也找不到其他工具。打开后真正能用哪些仍按档位：AI 调用档位不允许的工具时，SDK 回「unknown tool」，和原来一样。
2. **`inTx` 嵌套用 SAVEPOINT**：计划写事务里的 `inTx` 直接复用外层事务。改成在外层事务里开一个 SAVEPOINT：一个 `store` 方法失败时，先撤掉它自己写了一半的，每个方法照旧是「要么全做要么不做」，整个事务回不回滚由调用方决定（MCP 的写工具出错都整个回滚）。否则调用方要是吞掉错误接着做，半截的写入会跟着提交。
3. **「正在编辑」的检查留在事务里**：计划写放在事务前。实际还在原来的位置（写备注之前），事务视图把它转给原来的 `Atlas`。它只读内存，很快，不会拖长事务；挪到事务前反而多出「检查完、写之前用户开始编辑」的空档。
4. **`RecordAIChange` 仍调用 `changed`**：计划想删掉。保留，因为在事务里它只是记下项目，提交后和其他改动去重，一个项目只通知一次；在事务外调用直接报错。为了测「提交后才通知」，`atlas.go` 加了测试用的 `broadcastChanged` 变量。
5. **重发的规则**：计划写不自动重发。实际加了一条：请求确实没送到程序（连不上、401、404，`notTaken`）时换连接重发一次，这时一定没有生效，AI 不用自己重试；送到之后断开的照计划回错、不重发。最初的实现是写请求失败就重发，写 `TestMCPBridgePendingCalls` 时发现 SDK 的写要等到服务端回复才返回，请求送到之后断开也算写失败，写入类的会做两次，于是收窄成现在的规则。
6. **新协议（2026-07-28）**：没有会话，不需要保活和重放初始化，换连接后只重发 `subscriptions/listen`。直接连 HTTP 的新协议客户端每个请求都是新的服务端会话，改动记录按会话分组靠转接带的 id；直连的客户端每次调用各算一组。
7. **冒烟测试的 `atomic` 一项**：计划写「类型写错」。类型现在由 schema 拒绝，根本进不了处理函数，测不到事务，改成「模块写一个不存在的」。用户验收第 4 条已同样改成不存在的模块。
8. **配置字段**：为了测试，`Bridge.KeepAlive`、`Bridge.StartWait`、`Host.SessionTimeout` 做成了字段，零值是正式的默认值（5 分钟、15 秒、30 分钟）。

## 遗留

1. **用户验收**：[00-overview 的真实使用验收](./00-overview.md#验收标准) 8 条，加上设置页「写入范围」卡片的样子。
2. **已知限制，没有在这次处理**：
   - 旧协议下转接收不到服务端主动发的通知（例如用户在设置里改了档位后服务端发的 `tools/list_changed`）。原来就这样：转接用的是 SDK 的底层连接，拿不到旧协议的独立 SSE 流。所以改档位后，AI 软件要等它重新列工具才看到新的列表；转接自己换连接时发的 `list_changed` 不受影响。
   - 新协议的客户端开着 `subscriptions/listen` 时，程序停止服务最多等 2 秒（SDK 的关闭超时），原来就有。
   - Codex 不告诉对话 id，「这次对话」对 Codex 只能按这次转接（Codex 的这次运行）认，隔天接着聊算新的一次。
3. **发版**：提交、推送、发版都要用户另外授权。建议和原计划的 MCP 功能合在同一个版本里发，`CHANGELOG.md` 发版时写。
