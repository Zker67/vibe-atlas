# 09 实施报告

日期：2026-12-11　状态：`[partial]`：第一期和第二期都已实现，自动测试和打包冒烟测试通过，等用户验收

## 第一期

### 实际改动

| 范围 | 文件 | 内容 |
|---|---|---|
| 数据层 | `internal/store/ai_changes.go`（新）、`store.go`、`items.go`、`projects.go`、`activity.go`、`search.go` | 迁移 12（结构版本 13）新建 `ai_changes` 表；`Item.AIChange` / `Project.AIChange`；`RecordAIChange`、`AIChangeCount`、`PurgeAIChangesBefore`；`WriteItemNote` / `WriteProjectDescription`（追加 / 替换，带版本号，冲突返回 `*ConflictError`）；`CreateItems`（整批一个事务）；`CreateItem` 拆出 `checkNewItem` / `insertItem` 供两者共用 |
| MCP 服务 | `internal/mcp/`（新，带中文 README） | 15 个工具、权限档位、三层说明（`Instructions` + `guide/` 五个主题 + 工具描述）、本机 HTTP 端点和 `mcp.json`、stdio 转接和替代服务 |
| 接进程序 | `mcp_host.go`（新）、`main.go`、`app.go`、`atlas.go` | `mcp` 子命令在 `main` 最前面；`--background` 静默启动、第二个实例带这个参数时不弹主窗口；窗口就绪后后台开启服务；`Settings.mcpTier`；绑定方法 `SetMCPTier`、`MCPStatus`、`MCPSetup`、`RegenerateMCPToken`、`SetEditing`；AI 改动每小时清理超过 90 天的 |
| 界面 | `settings-ai.tsx`（新）、`settings-dialog.tsx`、`command-palette.tsx`、`help-dialog.tsx`、`item-marks.tsx`、`queue.tsx`、`item-detail.tsx`、`overview.tsx`、`immersive-note.tsx`、`src/state/editing.ts`（新）、`src/state/dialogs.ts`、`src/mygo.ts`（生成） | 设置「AI 接入」页；命令面板「设置：AI 接入」；使用说明「AI 接入」一节；「AI 改过」标记（队列行、详情时间线、项目说明卡片）；备注、沉浸式编辑、项目说明的编辑器上报「正在编辑」 |
| 测试 | `internal/store/ai_changes_test.go`（新）、`mcp_test.go`（新）、`smoke_mcp.go`（新）、`smoke.go`、`projects_test.go`、`schedule_test.go` | 见下面「验证结果」；两个旧的升级测试跟着结构版本改了期望 |
| 依赖 | `go.mod`、`go.sum` | 新增 `github.com/modelcontextprotocol/go-sdk` v1.9.1 |
| 文档 | `AGENTS.md`、`README.md`、`docs/product.md`、`docs/api.md`、`docs/operations.md`、`docs/architecture/*.md`、`docs/archive/dropped-ideas.md`、`internal/store/README.md` | 不变量、产品规则和已实现功能、MCP 合同、运行和排查、结构、选型、单一信息源 |

### 验证结果

| 检查 | 结果 |
|---|---|
| `bun run typecheck`、`bun run lint` | 通过 |
| `bun test tests` | 78 个通过 |
| `CGO_ENABLED=0 go vet ./...`（另外 `GOOS=darwin` vet 了 `internal/mcp`） | 通过 |
| `CGO_ENABLED=0 go test ./...` | 全部通过；新增 `internal/store` 4 个、根目录 `TestMCP*` 12 个集成测试（真实 SQLite、真实 `Atlas`、官方 SDK 客户端，含真实 HTTP 端点和 stdio 转接） |
| `bun run build` + 打包后冒烟测试（临时数据目录和 WebView 目录） | 退出码 0，`"ok": true`；新增的 `mcp` 一节 10 项全部通过：打开权限后 `mcp.json` 就绪、`Vibe Atlas.exe mcp` 真实转接、读到说明、`get_context` 认出打开的项目、记一条后队列显示并带「smoke-test 通过 MCP 新建」标记、改成进行中、正在编辑时改备注被拒、关闭后端口不再监听 |

**没有自测的**：

- 程序没在运行时由转接静默启动（`--background`）：本机正在运行的安装版占着单实例锁，现在测会碰到它，也测不到新代码。用户验收第 7 步覆盖。
- 设置页、标记、使用说明的视觉效果：按约定交给用户在真实窗口里看。

### 偏离计划的地方

1. **表名**：计划写的 `activity`，实际叫 `ai_changes`。数据层已有 `activity.go`（「全部项目」的最近改动），同名容易混。
2. **档位不够时的报错**：档位不允许的工具根本不出现在工具列表里，硬调用时 SDK 返回「unknown tool」。`permission_denied` 只出现在工具内部更细的限制上：`edit` 档位下 `create_items` 带状态、`update_project` 改阶段或名称。
3. **「正在编辑」的续期**：计划写「每次保存时再报一次」，实际改成编辑器有焦点时每分钟报一次。原因：把续期放进保存回调会形成循环引用，被 lint 拦下。效果相同，10 分钟没收到就过期。
4. **项目参数**：`get_project` 等工具在计划的基础上多了 `org` 参数，用来指定「杂务」属于哪个组织。
5. **转接连不上时**：不是直接退出，而是在 stdio 上提供一个只有 `get_context` 的替代服务，`instructions` 和工具都说明原因（例如「AI 接入没有打开」），AI 能直接转告用户。
6. **「AI 改过」标记的范围**：做了队列行、详情时间线、项目说明卡片；「全部项目」页的改进点清单没有加，留作后续。

### 后续遗留

- 用户验收（[00-overview.md](./00-overview.md#验收标准) 的 8 条），尤其是第 7 条静默启动。
- 发版：`CHANGELOG.md`、版本号（当前 `mygo.config.ts` 是 0.11.1）、提交和推送都要用户另外授权。
- 第二期见下面。

## 第二期

按 [07-phase-2.md](./07-phase-2.md) 的 1～4 实现；5 的两个候选（资源订阅、新建项目要用户确认）没做。

### 实际改动

| 范围 | 文件 | 内容 |
|---|---|---|
| 数据层 | `internal/store/store.go`、`ai_changes.go`、`ai_undo.go`（新）、`texts.go` | `ai_changes` 加 `session`、`prev_at`、`undone_at` 和索引 `ai_changes_by_session`；「AI 改过」标记不算撤回过的；`AIChanges(filter)`、`SessionChanges`、`UndoAIChanges(ids, force)`（一个事务、每条一个 SAVEPOINT、最后的先撤、冲突不带 `force` 时整批不做）；`TextsWith` 把改动记录里的 `image:` 算作引用 |
| MCP | `internal/mcp/server.go`、`tools_write.go`、`prompts.go`（新）、`describe.go`（新）、`bridge.go`、`http.go`、`backend.go`、`guide/tools.md`、`guide/workflow.md` | 每个连接一个会话 id；写工具记下撤回要的原值和改之前的 `updated_at`；`create_items` / `update_item` 加 `linkSession`、`images`；提示词 `start_next`、`wrap_up`（档位不是 `off` 时提供，发 `prompts/list_changed`）；`Describe` 写改动的一句话；转接用请求头带工作目录和 `CLAUDE_CODE_SESSION_ID`；`Backend` 加 `SaveImageFile`、`Sessions`、`AIChanges` |
| 接进程序 | `mcp_host.go` | 绑定方法 `AIChanges`、`UndoAIChange`、`UndoAISession`；`mcpBackend` 实现新加的三个方法；转接带上 `AgentHeaders()` |
| 界面 | `ai-changes.tsx`（新）、`main-app.tsx`、`state/dialogs.ts`、`settings-ai.tsx`、`item-detail.tsx`、`overview.tsx`、`item-marks.tsx`、`command-palette.tsx`、`help-dialog.tsx`、`src/mygo.ts`（生成） | 「AI 改动记录」弹窗；入口：设置 → AI 接入 底部「改动记录」和近 24 小时的次数、详情时间线 AI 那一步的「查看」、项目说明卡片的「AI 改过」标记（变成按钮）、命令面板；使用说明加了改动记录、两个斜杠命令、链接对话和截图 |
| 测试 | `internal/store/ai_undo_test.go`（新）、`ai_changes_test.go`、`projects_test.go`、`mcp_undo_test.go`（新）、`smoke_mcp.go` | 见下面 |
| 文档 | `README.md`、`docs/product.md`、`docs/api.md`、`docs/operations.md`、`docs/architecture/project-structure.md`、`internal/mcp/README.md`、`internal/store/README.md`、本计划 | 规则、已实现功能、绑定和类型、MCP 合同（提示词、转接请求头、新参数）、表结构、冒烟测试说明、排查 |

### 验证结果

| 检查 | 结果 |
|---|---|
| `bun run generate`、`bun run typecheck`、`bun run lint` | 通过 |
| `bun test tests` | 78 个通过 |
| `CGO_ENABLED=0 go vet ./...`（另外 `GOOS=darwin` vet 了 `internal/mcp`、`internal/store`） | 通过 |
| `CGO_ENABLED=0 go test ./...` | 全部通过；新增 `internal/store` 3 个（按会话依次撤回、冲突与强制、改动记录里的图片引用），根目录 6 个（`TestMCPUndoEachTool` 覆盖 8 个写工具的撤回和改动文字，`TestMCPUndoSession`、`TestMCPPrompts`、`TestMCPImages`、`TestMCPSessionLink` 经真实 HTTP 端点和转接、`TestMCPAgentHeaders`） |
| `bun run build` + 打包后冒烟测试（临时数据目录和 WebView 目录） | 退出码 0，`"ok": true`；`mcp` 一节 13 项全部通过，新增 `prompted`（经真实 stdio 转接列出两个提示词，`wrap_up` 带着这次的改动）、`logged`（改动记录两条，文字是「开始『…』」「新建『…』」）、`undone`（撤回「开始」没有冲突，队列标记回到「smoke-test 通过 MCP 新建」） |

**没有自测的**：

- 改动记录弹窗、标记按钮、使用说明新增内容的视觉效果：按约定交给用户在真实窗口里看。
- 真实 Claude Code 里的斜杠命令和 `CLAUDE_CODE_SESSION_ID`：转接读环境变量、带请求头、`linkSession` 用它都测过（`TestMCPAgentHeaders`、`TestMCPSessionLink`），Claude Code 实际有没有设这个变量要用户接入后确认（context7 查到的文档写明会设）。
- Codex 的对话链接：Codex 不给 MCP 服务传线程 id（context7 查到的源码），只能按工作目录找 30 分钟内的最新对话，依赖本机的会话来源，没有写自动测试（会读本机真实的会话）。

### 偏离计划的地方

1. **迁移**：没有新加迁移，而是把三列直接加进迁移 12。迁移 12 还没发过版（0.11.1 是结构版本 12），核对过本机正式版和开发版的数据文件都还是版本 12，没有已经升到 13 的数据。
2. **记录进不进业务事务**：评估后不放进去。业务方法和界面共用，为留痕给每个方法加参数改动面太大；记录没写上的后果只是这次改动没有标记、不能从记录里撤回，数据本身不受影响。写进了 `internal/store/README.md`。撤回本身是一个事务。
3. **撤回的冲突判断**：计划写「`updated_at` 变了就冲突」。实际上同一次会话里连续改同一条时，后一处让前一处也「变了」；所以撤回时把 `updated_at` 放回改之前的值（新加的 `prev_at`），按最后的先撤，前一处就又对得上。移动不一定改 `updated_at`，改为比较现在的项目和上级是不是 AI 移过去的位置。
4. **会话**：用服务端给每个连接分配的 id（不是传输层的会话 id，内存传输和 stdio 时没有），改动记录按「同一个 AI 软件、同一个会话、连续」分组。
5. **会话链接**：没有加新工具，而是 `create_items` / `update_item` 的 `linkSession` 参数；会话 id 由转接从环境变量读，AI 自己不用知道。
6. **图片**：只收本机路径，不收 base64（base64 会让 AI 的调用参数很大，AI 软件里截图本来就是文件）。
7. **跨项目移动的撤回**：放回原项目、原模块、原位置，但子改进点的模块不恢复（移到别的项目时整棵树的模块都清掉了），和别的条目之间的前置也不恢复。随父条目一起移过去的子改进点不单独记录，撤回父条目时一起回来。
8. **改名后撤回**：恢复标题时不恢复「标题跟随子改进点」的自动标题标记。

### 后续遗留

- 用户验收：改动记录弹窗的样子和撤回体验；在 Claude Code 里试 `/vibe-atlas:start_next`、`/vibe-atlas:wrap_up`；让 AI 用 `linkSession` 链接对话后，在 Vibe Atlas 里点链接能回到那次对话。
- 「全部项目」页的清单仍然没有「AI 改过」标记（第一期遗留）。
- 发版、提交、推送要用户另外授权。
