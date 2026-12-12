# 07 第二期

状态：`[partial]`：1～4 已实现，自动测试和打包冒烟测试通过，等用户验收；5 的两个候选没做。实施情况见 [09-implementation-report.md](./09-implementation-report.md#第二期)

## 1. AI 改动记录页和撤回

- 入口：设置 →「AI 接入」里的「改动记录」，以及详情时间线上那一步的「查看」；
- 列表按时间倒序，按会话（客户端加连接时间）分组，每条写成「Claude Code 把『XX』标为完成」，可以按项目筛选；
- **撤回**：用 `before` 还原对应字段。如果对象在 AI 之后又被用户改过（`updated_at` 已经变了），提示冲突，不直接覆盖；也提供「撤回这次会话的全部改动」，按逆序执行，在一个事务里完成；
- `trash_items` 的撤回就是 `RestoreBatch`；`create_items` 的撤回是把建出来的条目移进回收站；
- 这时要让图片清理把 `activity.before` / `after` 里的 `image:` 算作引用（`texts.go` 的 `TextsWith`），或者在撤回时检查图片是否还在；
- 要评估把记录写进业务事务（store 层带上 `Actor`），保证改动和记录一起成功或一起失败。

## 2. MCP prompts

- `start_next`：「开始下一条」。读 `get_context` 和 `ready` → 列出建议 → 用户选定后标为进行中，把这条复制成提示词；
- `wrap_up`：「收尾本次会话」。汇总这次会话改了哪些条目 → 问用户哪些标完成 → 把遗留问题记成改进点；
- Claude Code 会把 MCP prompts 显示成斜杠命令，实施时用 context7 核对命名规则。

## 3. 会话链接

- `update_item` 支持 AI 把自己当前会话的链接写进 deeplink（Claude Code 的 `claude-session:<id>`、Codex 的链接格式），前提是客户端能拿到自己的会话 id。实施时调研各客户端有没有这个能力；
- 复用 `internal/sessions` 现有的链接格式，不新增格式。

## 4. 往备注里写图片

- `update_item` 支持传本机图片路径或 base64，存进数据目录的 `images/`，换成 `image:` 引用，复用 `images.go` 的保存逻辑；
- 限制大小和格式，和粘贴图片的规则一致。

## 5. 候选（不一定做）

（2026-12-11 评审后决定两个都不做：资源订阅的客户端支持很少，新建项目由人决定；见 [加固计划](../2026-12-11-mcp-hardening/00-overview.md)。）

- 资源订阅：`atlas://project/{id}` 变化时通知客户端；
- 新建项目的工具：要在界面上弹确认框，由用户点确认才建。
