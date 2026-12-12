# 01 长会话连接：会重连的转接

状态：`[partial]`：已实现，等用户验收（见 [实施报告](./09-implementation-report.md)）

## 目标

AI 对话开着的整个过程里，`vibe-atlas mcp` 转接进程一直可用：空闲再久、程序重启、token 重新生成、权限从关闭切到打开，下一次调用都能直接成功。转接进程只在 AI 软件关掉它时退出。

## 现状

| 问题 | 位置 | 后果 |
|---|---|---|
| 服务端会话空闲 30 分钟关闭，SDK 只在收到客户端新请求时续期，转接不发保活 | `internal/mcp/http.go:145`；SDK `streamable.go` 的 `startPOST` / `endPOST` | 开头 `get_context`、写 40 分钟代码、再 `wrap_up`：会话已被关掉 |
| 转接是两条原样转发的管道，任何一边出错就整个退出 | `internal/mcp/bridge.go:85-110` | 程序重启、自动更新、重新生成 token、权限切到关闭再打开，已开着的对话都失去工具 |
| 连不上时的替代服务一直跑到进程结束，不再重试 | `internal/mcp/bridge.go:71-78`、`:160-176` | 用户按提示去设置里打开 AI 接入后，这次对话还是连不上 |
| 改动记录的会话 id 按服务端连接分配 | `internal/mcp/server.go:84-96` | 重连后是新的 id，`wrap_up` 的清单和「撤回这次会话」都断成两截 |

## 做法

### 1. 先复现

写一个会失败的集成测试：真实的 `Host`（空闲超时调成 300 毫秒）加转接，调用一次、等 1 秒、再调用，期望第二次成功。现在应该失败。复现不了就回到 [00](./00-overview.md#假设与风险) 调整：只做重连，不做保活。

为了能测，`Host` 的空闲超时和转接的保活间隔改成可设置的字段，默认值不变（30 分钟、5 分钟）。

### 2. 转接改成认得消息的代理

`Bridge.Run` 不再是两条对称的管道，而是一个状态机。SDK 的 `Connection.Read` 返回的是 `jsonrpc.Message`，能分辨请求、响应和通知，取到方法名和 id。

**下游**（AI 软件，stdio）只连一次，关了转接就退出。

**上游**是一个可以更换的连接，有两种：

- 真实服务：连到程序的 HTTP 端点（现在的做法）；
- 替代服务：进程内的一个 `sdk.Server`（用 SDK 的内存传输连接），只有一个 `get_context`，调用它返回当前连不上的原因。

转接要记住的东西：

| 记什么 | 用途 |
|---|---|
| AI 软件发来的 `initialize` 请求和 `notifications/initialized` | 换上游时重放 |
| 第一次 `initialize` 响应里的协议版本 | 换上游后对比，不同就退出 |
| 已经转给上游、还没等到响应的请求 id | 上游断开时逐个回错误 |
| 自己发出的请求 id（保活、重放的初始化），用固定前缀 | 它们的响应不转给下游 |

**换上游的步骤**：连上新的上游 → 重放 `initialize`（换成转接自己的 id，响应不转给下游）→ 重放 `notifications/initialized` → 给下游发 `notifications/tools/list_changed` 和 `notifications/prompts/list_changed`，让 AI 软件重新列工具。

**什么时候换**（懒重连，只在 AI 软件发来请求时才动）：

| 现在的上游 | AI 软件发来请求时 |
|---|---|
| 真实服务，连接正常 | 直接转发 |
| 真实服务，已经断了（读写出错、保活失败、收到 401 或 404） | 重新读 `mcp.json` 找程序；找到就换上去再转发；找不到就换成替代服务再转发 |
| 替代服务 | 先花很小的代价重新找一次程序（只读 `mcp.json` 和探活，两次之间至少隔 2 秒）；找到就换成真实服务再转发，找不到就交给替代服务回答 |

**什么时候静默启动程序**：只有 `tools/call` 和 `prompts/get` 会在程序没运行时启动它（和现在第一次连接时的行为一样）。列工具、保活、初始化这些请求不启动程序。这样用户退出程序后，不会因为 AI 软件的后台请求被立刻拉起来。

**上游断开时没回来的调用**：逐个给下游回 JSON-RPC 错误「Vibe Atlas 刚刚重启或断开了，请重试这次调用」。不自动重发，因为写入可能已经生效。

### 3. 保活

转接每 5 分钟给真实服务发一次 `ping`（自己的 id，响应不转给下游）。失败就把上游标成已断，等下一次请求再重连；保活本身不启动程序。

服务端的 30 分钟空闲超时保留：转接被强行杀掉时，设置页「连接状态」里的那一项最多 30 分钟后消失。

### 4. 两种上游给出同样的说明和能力

- `Instructions` 末尾加一句，两种上游都用这一份：「如果 get_context 报告 Vibe Atlas 用不了，把原因转告用户；用户处理好之后再调用一次 get_context 就能继续，不用重启对话。」替代服务不再把原因写进 `Instructions`（那是连接时的一次性文字，之后改不了）；
- 替代服务声明和真实服务一样的能力（工具、提示词、资源，带 `listChanged`），提示词和资源列表为空。否则 AI 软件一开始连到替代服务后，不会再去列提示词。

### 5. 改动记录的分组不随重连断开

- 转接启动时生成一个随机的转接 id，随每个请求带上请求头 `X-Vibe-Atlas-Bridge`（和现有的 `X-Vibe-Atlas-Cwd`、`X-Vibe-Atlas-Agent-Session` 一起，`AgentHeaders` 里加）；
- `Service.newCall` 取会话 id 的顺序：转接 id → 没有就用现在按连接分配的 id（直连 HTTP 的客户端）；
- 这样同一个转接进程的改动始终是一组，重连、换 token 都不影响。按 AI 对话归属的那一层放在 [04](./04-scope-ownership-dedup.md)。

### 6. `RegenerateMCPToken` 的注释变成真的

`mcp_host.go:405` 写着「The stdio bridge reads it by itself」，现在对已经开着的对话不成立。做完第 2 步后成立：旧 token 的请求收到 401，转接重新读 `mcp.json` 换上新 token。

## 涉及文件

| 文件 | 改动 |
|---|---|
| `internal/mcp/bridge.go` | 重写 `Run`：状态机、换上游、重放、保活、未完成请求的错误回复；`standIn` 改成返回一个可连接的上游；`reach` 拆出「只找不启动」的变体 |
| `internal/mcp/http.go` | 空闲超时改成 `Host` 的字段；`bearer` 带上转接 id |
| `internal/mcp/server.go` | `HeaderBridge` 常量；`newCall` 的会话 id 取法 |
| `internal/mcp/guide.go` | `Instructions` 加一句 |
| `mcp_host.go` | `RegenerateMCPToken` 的注释 |

## 成功标准

- 第 1 步的复现测试通过；
- 同一个 stdio 客户端会话里：服务停掉再用新 token 启动，下一次 `tools/call` 成功，客户端收到 `tools/list_changed`；
- 转接启动时 AI 接入是关的：`get_context` 返回「没有打开」；打开后再调一次 `get_context` 返回真实数据，重新列工具能看到当前档位的全部工具；
- 程序没在运行时，`tools/list` 不启动程序，`tools/call` 启动；
- 重连前后两次写入，`ai_changes.session` 相同；
- 上游断开时挂着的调用收到上面那条错误，不会一直等；
- 下游关闭后转接进程退出，退出码 0。

## 失败分支和回滚点

- 重放初始化后协议版本不同：转接退出，stderr 写明原因，由 AI 软件重启它；
- SDK 的 `jsonrpc` 类型不够用（取不到方法名或改不了 id）：退一步用 `jsonrpc.EncodeMessage` / `DecodeMessage` 在字节层面处理；再不行就回到 [00](./00-overview.md) 改方案；
- 回滚：这一阶段只动 `internal/mcp` 和一处注释，整个提交 `git revert` 即可回到原样转发。

## 待实施时确认

- 用 context7 核对 `github.com/modelcontextprotocol/go-sdk` v1.9.1 的 `jsonrpc.Request` / `Response` / `MakeID`、`NewInMemoryTransports`、`StreamableClientTransport` 在 401 和 404 时返回什么错误；
- Claude Code 和 Codex 收到 `tools/list_changed` 后会不会重新列工具（评审时没有核实）；不会的话，替代服务切到真实服务后只有 `get_context` 能用，需要在错误文字里提示用户重连一次；
- 程序没开时静默启动（`--background`）的端到端自测，原计划因为本机安装版占着单实例锁没做，这里仍然留给用户验收。
