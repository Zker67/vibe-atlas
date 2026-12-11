# 01 技术验证与服务底座

状态：`[partial]`：已实现；「程序没开时静默启动」没有端到端自测（见下面「验证结论」）

## 目标

先验证两件没有把握的事，再搭好 MCP 服务的底座：程序内的 HTTP 端点、`mcp.json`、token、stdio 转接子命令、程序没开时静默启动。这一阶段结束时，MCP 客户端已经能连上，并且能调用一个占位工具 `ping`。

## 1. 技术验证（先做，结论写进本文件末尾）

| 验证项 | 做法 | 通过标准 | 不通过时 |
|---|---|---|---|
| GUI 子系统的 exe 能不能做 stdio | 在 `main.go` 里临时加一个 `mcp` 分支，回显 stdin；用 `bun run build` 打包后，让 Claude Code 用 `command` 方式启动它 | 客户端能完成 initialize，没有弹出黑框 | 在 `resources/` 另带一个控制台转接程序（`cmd/vibe-atlas-mcp`，打包时编进去），设置页的接入命令改为指向它 |
| 官方 Go SDK | 用 context7 查 `github.com/modelcontextprotocol/go-sdk` 的最新版本，核对 `mcp.NewServer`、`ServerOptions.Instructions`、`AddTool`、`AddResource`、`NewStreamableHTTPHandler`、`StreamableHTTPOptions`（本机防护、请求体上限）、`ToolAnnotations` | 能在 `go 1.27` 下编译；`CGO_ENABLED=0` 也能编译 | 记下差异，修改 02、03 的写法 |
| 在 `App.Run` 之前取数据目录 | `mcp` 分支里调用现有的 `dataDir()` | 开发版和正式版各自取到自己的目录 | 转接程序改为从环境变量或固定规则推出目录 |
| 静默启动 | 用 `--background` 启动程序 | 只出现托盘图标，没有主窗口；单实例锁照常工作 | 调整 `app.start` 显示主窗口的条件 |

## 2. 目录与文件

新增 `internal/mcp/`（附带中文 `README.md`）：

| 文件 | 职责 |
|---|---|
| `server.go` | 组装 `mcp.Server`：名称 `vibe-atlas`，版本取程序版本，`Instructions`，按档位注册工具，注册资源 |
| `backend.go` | 窄接口 `Backend`：列出 MCP 要用的 `Atlas` 方法，以及 `Tier()`、`Editing()`、`Record(...)`。`Atlas` 实现它，测试也用真实的 `Atlas` |
| `tools_read.go` / `tools_write.go` | 工具实现，见 [02](./02-tools.md) |
| `guide.go` + `guide/*.md` | 说明，`go:embed`，见 [03](./03-guide.md) |
| `http.go` | 本机监听、Bearer token 校验、请求体上限、`mcp.json` 的读写 |
| `bridge.go` | stdio 转接：读 `mcp.json` → 探活 → 必要时静默启动程序 → 把 stdio 和 HTTP 端点双向转发 |
| `*_test.go` | 集成测试，见 [06](./06-tests-docs.md) |

根目录：

- `main.go`：在 `mygo.Bind` 之前判断 `os.Args[1] == "mcp"`，交给 `mcp.RunBridge(dataDir)` 后直接退出。转接进程不加单实例锁，不初始化窗口，也不打开数据库。再加上对 `--background` 参数的处理；
- 新增 `mcp_host.go`：`app` 持有 MCP 服务，提供 `startMCP()` 和 `stopMCP()`。`app.start` 在窗口就绪后用 goroutine 启动；开关或档位变化时重启；退出时关闭服务并删除 `mcp.json`。

## 3. 服务细节

- **监听地址**：只监听 `127.0.0.1`。默认端口固定（暂定 `47767`，实施时检查与常见软件不冲突），被占用就换一个随机端口；实际端口写进 `mcp.json`，在设置页显示；
- **路径**：`/mcp`；
- **token**：第一次打开开关时生成 32 字节随机数（base64url 编码），存在 `settings` 表的 `mcp_token` 里。设置页可以「重新生成」，重新生成后旧连接失效；
- **校验**：
  - 没有带 `Authorization: Bearer <token>` 的请求返回 401；
  - 保留 SDK 默认的 DNS rebinding 防护，不设 `DisableLocalhostProtection`；
  - 再套一层标准库的 `http.NewCrossOriginProtection()`，挡住浏览器发来的跨站请求；
  - 请求体上限 1 MB；
- **会话**：用有状态的 Streamable HTTP，空闲 30 分钟关闭。用 `InitializedHandler` 记下客户端报的 `clientInfo.name`（例如 `claude-code`、`codex`），写改动记录时要用；
- **`mcp.json`**（数据目录里）：

  ```json
  { "port": 47767, "token": "…", "pid": 12345, "version": "0.12.0" }
  ```

  文件权限设为只有当前用户能读写（Windows 下数据目录本来就在用户目录里）；开关关闭或程序退出时删除。

## 4. stdio 转接（`vibe-atlas mcp`）

1. 按 `dataDir()` 找到 `mcp.json`；
2. 文件存在时，对 `/mcp` 发一次带 token 的探活请求：
   - 通了，就进入转发；
   - 文件不存在，或者 pid 已经不在了：用 `--background` 启动同一个 exe，每 200 毫秒查一次 `mcp.json`，最多等 15 秒；
3. 程序在运行但 MCP 开关是关的（`mcp.json` 不存在，但单实例锁被占着）：不要改用户的设置，用 MCP 的方式返回错误「Vibe Atlas 的 AI 接入没有打开：请在 设置 → AI 接入 里打开」；
4. 转发：用 SDK 的 stdio transport 接客户端，用 SDK 的 Streamable HTTP client transport 接程序，两边的消息原样转发；
5. 程序中途退出（比如用户退出了托盘）：转接进程返回错误后退出，由客户端负责重连。

转接进程**不直接读写数据库**，所以只有一个进程在写库，所有规则只在一个地方执行。

## 5. 静默启动（`--background`）

- 带 `--background` 启动时，`app.start` 不显示主窗口，只建托盘；
- 已经有实例在运行时，带 `--background` 的第二个实例直接退出，**不要**触发 `OnSecondInstance` 去弹出主窗口。做法：把参数传给 `OnSecondInstance`，在那里判断参数，带 `--background` 就什么都不做；
- MCP 开关是关的时，静默启动后也不打开 MCP，转接按第 4 节第 3 条报错。

## 成功标准

- `vibe-atlas mcp` 在 Claude Code 里显示为已连接，能调用 `ping`；
- 程序没开时调用，会自动静默启动，托盘出现，没有主窗口；
- 不带 token 或 token 错误的 HTTP 请求返回 401；`Host` 头不是本机地址的请求返回 403；
- 关掉开关后，端口不再监听，`mcp.json` 被删除；
- 冷启动时，快捷键呼出快速记录的速度和改动前没有差别（MCP 在窗口就绪之后才启动）。

## 回滚点

本阶段只新增文件，并在 `main.go`、`app.go` 里加了入口。撤掉 `mcp` 分支和 `startMCP` 的调用就能完全回到原来的行为。

## 验证结论

2026-12-11：

| 验证项 | 结论 |
|---|---|
| GUI 子系统的 exe 做 stdio | **通过**。`-H windowsgui` 编出的程序在 bash 管道和 node `spawn` 下收发正常；打包后的冒烟测试用 `Vibe Atlas.exe mcp` 完成了真实的 MCP 会话。不需要另带控制台转接程序 |
| 官方 Go SDK | **通过**。`github.com/modelcontextprotocol/go-sdk` v1.9.1，`go 1.27`、`CGO_ENABLED=0` 下编译通过；`ServerOptions.Instructions`、泛型 `AddTool`、`RemoveTools`（自动发 `tools/list_changed`）、`AddResource`、`NewStreamableHTTPHandler`（默认 DNS rebinding 防护、`MaxRequestBodyBytes`）、`StreamableClientTransport`、`StdioTransport`、`CommandTransport`、`ToolAnnotations`、`ServerRequest.ClientInfo()` 都和计划一致 |
| 在 `App.Run` 之前取数据目录 | **通过**。`mcp` 分支在 `main` 最前面，复用 `dataDir()`；冒烟测试里转接子进程继承 `VIBE_ATLAS_DATA_DIR`，接到的是同一个数据目录 |
| 静默启动 | **代码已写好，没有端到端自测**。单实例锁按应用标识区分，本机正在运行的安装版会占着这把锁：现在测会把参数交给旧版（它不认识 `--background`，会弹出主窗口），也测不到新代码。留给用户验收第 7 步 |

和计划的出入：默认端口 `47767` 被占用时换随机端口（计划如此）；转接连不上时不直接退出，而是在 stdio 上提供一个替代服务说明原因，AI 能转告用户。
