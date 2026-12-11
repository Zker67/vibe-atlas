# internal/mcp — AI 接入（MCP）

Vibe Atlas 的 MCP 服务：给 Claude Code、Codex 这类 AI 编程软件用的工具、说明和资源，桌面程序在本机提供的 HTTP 端点，以及 AI 软件启动的 stdio 转接（`vibe-atlas mcp`）。用官方 Go SDK `github.com/modelcontextprotocol/go-sdk`。

工具本身不改数据：全部通过 `Backend` 接口调用桌面程序的 `Atlas`（根目录 `mcp_host.go` 里的 `mcpBackend`），和窗口走同一套方法，所以规则只在一处检查，界面立刻收到 `changed` 刷新。

## 文件

| 文件 | 内容 |
|---|---|
| `backend.go` | 包说明；`Backend` 接口：工具要读写的全部方法，加上 `Editing`（用户是否正在编辑某段文字）和 `RecordAIChange`（记下 AI 的改动） |
| `tier.go` | 权限档位 `Tier`：`off` 关闭 / `read` 只读 / `edit` 可改内容 / `full` 完全；每个工具要的最低档位 `toolTiers`；`ToolsOf` |
| `server.go` | `Service`：组装 `mcp.Server`（名称 `vibe-atlas`、`Instructions`、工具和提示词列表变化通知），`SetTier` 按档位增删工具和提示词（连着的客户端收到 `list_changed`），`Clients` 列出连着的 AI 软件；每个连接第一次出现时给一个会话 id（改动记录按它分组、`wrap_up` 按它取改动）；`newCall` 取出客户端名称、会话 id 和转接带来的请求头（`HeaderCwd`、`HeaderAgentSession`）；`addTool` 在调用时再查一次档位 |
| `tools_read.go` | 7 个读工具：`get_context`、`list_projects`、`get_project`、`list_items`、`get_item`、`search`、`get_guide` |
| `tools_write.go` | 8 个写工具：`create_items`、`update_item`、`set_item_status`、`update_project`、`create_module`、`link_items`、`move_items`、`trash_items`；每次改动都调用 `RecordAIChange`，带上会话、改之前的 `updated_at` 和撤回要用的原值（状态的各个时间、移动前的项目 / 上级 / 模块 / 前后两条）；`linkSession` 取当前对话的链接，`images` 把本机图片存成 `image:` 接在备注后面 |
| `prompts.go` | 两个提示词：`start_next`（项目、进行中、可以开始的、流程）和 `wrap_up`（这次连接的改动、进行中、收尾流程），文字按档位写 |
| `describe.go` | `Describe`：把一条改动写成一句话，如「把『切枪卡顿』标为完成」，改动记录和 `wrap_up` 共用 |
| `views.go` | 工具返回的结构（`ProjectView`、`ItemView`、`ItemRef`）和状态、类型、阶段的中文名 |
| `resolve.go` | 一次调用读到的组织和项目（`world`）；按 id、名称、文件夹路径、「杂务」找项目；按工作目录匹配项目（取最深的一个，Windows 和 macOS 不分大小写） |
| `errors.go` | 三种固定错误码：`permission_denied`、`user_editing`、`version_conflict` |
| `guide.go` + `guide/*.md` | 三层说明：`Instructions`（连接时下发）；`guide/` 里五个主题（`philosophy` 设计初衷、`concepts` 概念、`rules` 规则、`workflow` 推荐用法、`tools` 工具），`go:embed` 打进程序，由 `get_guide` 和资源 `atlas://guide/<主题>` 提供 |
| `http.go` | `Host`：在 `127.0.0.1` 上提供 `/mcp`（Streamable HTTP，会话空闲 30 分钟关闭，请求体最大 1 MB）和 `/health`；校验 `Authorization: Bearer <token>`，保留 SDK 的 DNS rebinding 防护，再套标准库的跨站请求防护；默认端口 `47767`，被占用时换一个随机端口；维护数据目录里的 `mcp.json` |
| `bridge.go` | `Bridge`：读 `mcp.json`，程序在运行且开着 AI 接入时把 stdio 和 HTTP 端点双向转发；程序没在运行时用 `--background` 静默启动它，最多等 15 秒；`AgentHeaders` 把工作目录和 `CLAUDE_CODE_SESSION_ID`（或 `CODEX_THREAD_ID`）做成请求头随每个请求带过去；连不上时在 stdio 上提供一个替代服务，`Instructions` 和 `get_context` 说明原因 |
| `process_windows.go` / `process_other.go` | 判断进程是否还在；启动程序时脱离转接进程（Windows 不带控制台、单独的进程组；其他平台单独的会话） |

## 约定

- 规则来自 `docs/product.md`；`guide/` 是写给 AI 的摘要和用法，改了概念或规则要一起改。根目录 `mcp_test.go` 的 `TestMCPGuideMatchesTheStore` 检查说明里的状态、类型、阶段与 store 一致，每个工具都写进了说明、每个参数都有描述。
- 工具参数和返回的描述写在结构体的 `jsonschema` 标签里，SDK 由它生成 JSON Schema；描述不能以 `WORD=` 开头。
- 不开放：设置、图标、绑定文件夹、流程图位置、彻底删除、删除项目 / 组织 / 模块、新建项目。
- `mcp.json`：`{ pid, enabled, port, token, version }`，只有当前用户能读写。开着 AI 接入时写全；关闭时只写 `pid`、`enabled: false`、`version`，转接看到后直接说明「没有打开」；程序退出时删除。

## 测试

集成测试在根目录的 `mcp_test.go` 和 `mcp_undo_test.go`（要用真实的 `Atlas`）：真实的 SQLite 数据文件、真实的 `Atlas`、官方 SDK 的客户端，覆盖说明和资源、档位、上下文和路径匹配、读工具、批量新建、备注追加 / 替换 / 冲突 / 正在编辑、状态和带着完成、项目说明和阶段、前置 / 移动 / 回收站、HTTP 的 token 和 Host 校验、stdio 转接和替代服务；第二期加上每个写工具的撤回、按会话撤回和冲突、两个提示词（按档位、按连接）、往备注放图片（好的、相对路径、不存在、不是图片、超过张数）、经转接链接 Claude Code 的对话、`AgentHeaders` 读环境变量。

```bash
CGO_ENABLED=0 go test -run TestMCP .
```

打包后的冒烟测试 `smoke_mcp.go` 用打包出的程序 `mcp` 子命令做真实的 stdio 转接，见 [docs/operations.md](../../docs/operations.md#打包后冒烟测试)。
