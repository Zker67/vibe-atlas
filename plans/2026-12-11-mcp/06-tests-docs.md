# 06 测试与文档

状态：`[done]`：测试和文档都已完成，见 [09-implementation-report.md](./09-implementation-report.md)

## 集成测试（真实环境，不用 mock）

按全局规则：每个新功能都要有对着真实环境的集成测试，覆盖正常流程、边界和错误。这里的「真实环境」指真实的 SQLite 数据文件、真实的 `Atlas`、真实的 MCP 协议往返。

### `internal/mcp`（`CGO_ENABLED=0 go test ./internal/mcp`）

- 每个测试新建一个临时数据目录和真实数据库，组一个真实的 `Atlas`（不启动窗口，事件广播换成计数器），再用官方 SDK 的客户端连接：
  - 协议层用 SDK 的内存 transport，测工具逻辑；
  - 另外有一组测试启动真实的 HTTP 服务（随机端口），测 token、`Host` 头、跨站请求、请求体上限；
- 覆盖矩阵：

| 范围 | 用例 |
|---|---|
| 连接 | initialize 拿到 `instructions`；资源列表有 5 个 guide；`clientInfo.name` 被记下 |
| `get_context` | `cwd` 正好是项目文件夹 / 在文件夹的子目录 / 两个项目嵌套时取最深的一个 / 大小写和斜杠不同 / 没有匹配；`doing` 跨组织；`due` 只含已到点的 |
| 读工具 | 名称、id、路径三种定位；找不到时给出相近的名字；分页；备注截断；`image:` 换成本机路径 |
| `create_items` | 一批带父子（`@0`）；模块不存在时 `createModule` 为真或假；第 3 条不合法时整批不建；`edit` 档位传 `doing` 被拒 |
| `update_item` | 追加备注；替换时缺版本号被拒；版本号过期返回 `version_conflict` 和当前内容；`SetEditing` 之后返回 `user_editing`，10 分钟后过期 |
| `set_item_status` | 开始、完成、带着完成子改进点、`reopen` 回到进行中、定时缺时间被拒；`edit` 档位被拒 |
| `update_project` | 追加说明；改阶段追加阶段历程；杂务改阶段报错 |
| `link_items` / `move_items` / `trash_items` | 绕圈被拒；跨项目移动带子孙；进回收站后在回收站里能恢复 |
| 档位 | 四个档位的工具列表；切换时收到 `tools/list_changed`；`off` 时端口关闭、`mcp.json` 被删除 |
| 留痕 | 每个写工具都写了 `activity`，`at` 等于对象的 `updated_at`；`Item.AIChange` 有值；用户再改后变成 `nil` |
| 事件 | 每个写工具都触发了 `Changed`，并且带对的 `projectId` |
| 说明一致性 | guide 里的状态、类型、阶段枚举和中文名与 store 的常量一致；每个工具和参数都有描述 |

### `internal/store`

- `TestOpenUpgradesVersion12`：迁移 12 的升级；
- `activity` 的读写和 90 天清理；
- `SetItemNoteIf` / `SetProjectDescriptionIf` 的版本比较；
- `CreateItems` 整批建树，失败时整批回滚。

### 转接（`bridge`）

- 用 `go test` 编出一个测试用的二进制，模拟「`mcp.json` 不存在 → 静默启动 → 就绪 → 转发」和「程序在运行但开关关闭 → 返回明确的错误」；
- stdio 在 GUI 子系统下能不能用，只能打包后实测，放进冒烟测试。

### 打包后冒烟测试（新增 `smoke_mcp.go`）

在 `VIBE_ATLAS_SMOKE_REPORT` 模式下、用临时数据目录运行：

1. 用绑定方法把档位设为 `full`，确认 `mcp.json` 已写出；
2. 起一个子进程运行打包后的 `vibe-atlas.exe mcp`，通过它的 stdio 依次调用 `get_context`、`create_items`、`set_item_status`；
3. 检查主窗口的队列里出现了这条（DOM），并带 AI 标记；
4. 档位设为 `off`，确认端口已关、`mcp.json` 已删除。

### 前端

- `bun test tests`：`SetEditing` 的上报时机（获得焦点、保存、失焦、卸载），用现有测试方式能测的部分；
- `bun run typecheck && bun run lint`。

## 文档同步（实施完成时）

| 文件 | 改动 |
|---|---|
| `AGENTS.md` | 「人工驱动」不变量（计划阶段已经改了）；规范约定加上「改了概念或规则时检查 `internal/mcp/guide/`」 |
| `docs/product.md` | 新增「AI 接入（MCP）」：概念（档位、AI 改过的标记）、规则、已实现的功能 |
| `docs/api.md` | MCP 合同：工具列表、档位、错误码、`mcp.json` 格式；新增的绑定方法和 `Settings` 字段 |
| `docs/operations.md` | 怎么接入、端口、`mcp.json`、怎么用 MCP Inspector 调试、冒烟测试怎么跑 |
| `docs/architecture/project-structure.md` | `internal/mcp/`、`mcp_host.go`、`smoke_mcp.go`、`settings-ai.tsx` |
| `docs/architecture/tech-stack.md` | 新依赖 `modelcontextprotocol/go-sdk`：版本、选型理由、验证结论 |
| `docs/architecture/source-of-truth.md` | 给 AI 的使用说明 → `internal/mcp/guide/` |
| `internal/mcp/README.md` | 新模块的中文说明（文件、约定、测试） |
| `internal/store/README.md` | `activity`、带版本号的写法、`CreateItems`、迁移 12 |
| `README.md` | 面向用户的「接入 AI」一节 |
| `CHANGELOG.md` | 发版时写 |
| `docs/archive/dropped-ideas.md` | 计划阶段已经把 MCP 移出放弃清单 |
| `plans/README.md`、本计划 | 状态、`09-implementation-report.md` |

## 验证命令

```bash
bun run generate          # 改了 atlas.go 的绑定方法以后
bun run typecheck && bun run lint && bun test tests
CGO_ENABLED=0 go vet ./... && CGO_ENABLED=0 go test ./...
bun run build             # 然后按 docs/operations.md 跑冒烟测试，务必指定临时数据目录
```
