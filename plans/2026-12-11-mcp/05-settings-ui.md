# 05 设置「AI 接入」分页

状态：`[partial]`：已实现，见 [09-implementation-report.md](./09-implementation-report.md)

## 目标

用户不用读文档，就能在设置里打开 MCP、选档位、把它接进 Claude Code 或 Codex，并看到有没有连上。

## 位置

`src/components/app/settings-dialog.tsx` 的 `TABS` 在「数据」前面加一页：`{ value: "ai", label: "AI 接入", icon: … }`；`SettingsTab` 类型加上 `"ai"`。新组件 `src/components/app/settings-ai.tsx`。

## 内容（从上到下）

1. **权限**：一个分段控件「关闭 / 只读 / 可改内容 / 完全」，下面一行小字说明当前档位能做什么（详细的放进 tooltip）。从「关闭」切到其他档位时，第一次弹一个确认框，用两三句话说明 AI 能改什么、改动会被标出、删除只进回收站；
2. **接入**（档位不是关闭时才显示）：
   - 客户端选择：Claude Code / Codex / 其他；
   - 一个只读的命令框加「复制」按钮：
     - Claude Code：用 stdio 转接，命令形如 `claude mcp add --scope user vibe-atlas -- "<程序路径>" mcp`（具体参数实施时用 context7 或官方文档核对）；
     - Codex：给 `config.toml` 的 `[mcp_servers.vibe-atlas]` 片段（`command` + `args = ["mcp"]`，同样实施时核对）；
     - 其他：通用 JSON（`command` / `args`），以及 HTTP 方式的地址；带 token 的版本要点开「显示 HTTP 接入方式」才出现；
   - 程序路径取当前运行的 exe 的路径；开发版显示提示「这是开发版，数据和正式版分开」；
3. **状态**：正在监听的端口、当前连着的客户端（名称和连接时长）；启动失败时显示原因（例如端口被占用后改用了随机端口，这是正常情况，只做提示）；
4. **安全**：「重新生成 token」按钮（要确认，说明旧的 HTTP 接入会失效，stdio 转接不受影响）；
5. 一个「AI 会读到的说明」链接：打开使用说明弹窗里新加的一节，内容和 `guide/philosophy.md` 一致，让用户知道 AI 收到的是什么。

## 文案原则

按用户偏好来：用使用者视角、紧凑；说明性的文字收进 tooltip；控件保持克制，不用渐变和发光。实施时加载 `zker67-ui-way` Skill 对照。

## 其他界面改动

- 使用说明弹窗（`help-dialog.tsx`）新增「AI 接入」一节；
- 托盘菜单不改。

## 成功标准

- 档位切换立即生效，`Settings` 广播后所有窗口一致；
- 复制出来的 Claude Code 命令在终端执行后，`claude mcp list` 里显示 vibe-atlas 已连接（用户验收时确认）；
- 视觉效果由用户在真实窗口里验收，不截图自验。
