# 04 权限、留痕和防止覆盖

状态：`[partial]`：已实现，见 [09-implementation-report.md](./09-implementation-report.md)

## 目标

在「状态由用户决定」的前提下放权给 AI：用户能控制 AI 能做到哪一步，能看出 AI 改了什么，AI 不会覆盖用户正在写的东西。

## 1. 权限档位

- 设置键 `mcp_tier`，取值 `off`（默认）/ `read` / `edit` / `full`，对应「关闭 / 只读 / 可改内容 / 完全」。各档位能用的工具见 [02](./02-tools.md#档位和工具对照)；
- `Atlas` 新增绑定方法 `SetMCPTier(tier)`，改完广播 `SettingsChanged`，并让 `app` 启动、停止 MCP 服务或更新它的档位（`off` ↔ 其他档位时启停服务；其他档位之间切换时只重新注册工具并发 `tools/list_changed`）；
- `Settings` 新增 `MCPTier`、`MCPPort`（实际端口，没在监听时为 0）、`MCPClients`（当前连着的客户端名称和连接时间）、`MCPError`（启动失败的原因）；
- token 只在设置页用「复制接入命令」的方式拿到，不在 `Settings` 里返回原文，免得出现在前端日志里。新增 `MCPConnectCommand(client)` 返回拼好的命令，以及 `RegenerateMCPToken()`。

## 2. 改动记录：`activity` 表

迁移 12（结构版本 12 → 13），只新建表，不用重建：

```sql
CREATE TABLE activity (
	id         INTEGER PRIMARY KEY,
	at         INTEGER NOT NULL,              -- 毫秒，等于被改对象改完后的 updated_at
	source     TEXT    NOT NULL CHECK (source IN ('mcp')),
	client     TEXT    NOT NULL DEFAULT '',   -- clientInfo.name，比如 claude-code
	action     TEXT    NOT NULL,              -- 工具名，比如 set_item_status
	target     TEXT    NOT NULL CHECK (target IN ('item', 'project', 'module', 'dep')),
	target_id  INTEGER NOT NULL,
	project_id INTEGER NOT NULL,
	before     TEXT    NOT NULL DEFAULT '',   -- 改动前的字段（JSON，只含改了的字段）
	after      TEXT    NOT NULL DEFAULT ''    -- 改动后的字段（JSON）
);
CREATE INDEX activity_by_target ON activity (target, target_id, at);
CREATE INDEX activity_by_at ON activity (at);
```

- 不加外键：对象删除后记录还在，第二期的改动记录页要能显示「已删除」；
- 写入位置：`internal/mcp` 调用 `Atlas` 方法成功后，通过 `Backend.Record(...)` 写入；`at` 取返回对象的 `UpdatedAt`。`before` 在调用前用读方法取到。这一步和业务改动不在同一个事务里，可能出现改动成功但记录没写上的情况，在 `internal/store/README.md` 里注明；第二期做撤回时再评估要不要放进同一个事务；
- 保留期：90 天，由现有的每小时清理任务（`storage.go` 的 sweeper）顺带删除；
- 新增 `store` 方法：`RecordActivity`、`ActivityOf(target, id)`、`PurgeActivityBefore`；
- 记录里的 `before` / `after` 可能含备注里的 `image:` 引用，但第一期**不**把它们算作图片引用（清理照常进行），在 07 里处理。

## 3. 界面上的「AI 改过」

- 判断规则：某个改进点或项目存在一条 `activity`，它的 `at` 等于该对象当前的 `updated_at`，就说明最后一次改动是 AI 做的。用户之后再改，`updated_at` 变了，标记自然消失，不用额外清理；
- **实施前要核对**：所有改改进点的 store 方法都会更新 `updated_at`（状态、移动、前置等）。没更新的，要么补上，要么在判断里排除它；
- `store.Item` 和 `store.Project` 新增 `AIChange *AIChange`（`client`、`action`、`at`），查询时用 `LEFT JOIN` 带出，只在命中时有值；
- 前端：
  - 队列行和全部项目页的清单：标题后面一个小的 AI 标记（克制的单色小图标，悬停提示「Claude Code 通过 MCP 修改 · 3 分钟前」）；
  - 详情的时间线：最后加一步「Claude Code 通过 MCP 修改了状态 · 时间」；
  - 项目说明：说明区右上角同样的标记；
  - 视觉细节交给用户在真实窗口里看，不截图自验。

## 4. 防止覆盖用户正在写的内容

两道防线：

1. **正在编辑时拒绝**：新增绑定方法 `SetEditing(kind, id)`（`kind` 为 `note` 或 `description`，`id=0` 表示结束）。详情的备注编辑器、沉浸式编辑和项目说明编辑器，在获得焦点、每次保存时上报，在失焦和卸载时清除。`Atlas` 按窗口记录，10 分钟没有再上报就视为过期。AI 要改正在编辑的备注或说明时，返回错误码 `user_editing`，提示「用户正在编辑这条的备注，请稍后再试，或者把内容记成新的子改进点」；
2. **版本号**：整段替换备注或说明时必须带 `expectedUpdatedAt`，和当前的 `updated_at` 不一致就返回 `version_conflict`，同时返回当前内容和新的 `updatedAt`，让 AI 合并后重试。追加时不要求版本号，追加操作在一个事务里读取原文、拼接、写回。

`SetItemNote` 和 `SetProjectDescription` 在 store 层新增带版本号的变体（`SetItemNoteIf`、`SetProjectDescriptionIf`），比较和写入放在同一个事务里。界面自己的保存路径不变。

## 5. 固定错误码

| code | 什么时候 | 返回里附带 |
|---|---|---|
| `permission_denied` | 档位不够 | 当前档位、需要的档位、「请用户到 设置 → AI 接入 调整」 |
| `user_editing` | 用户正在编辑这一条 | 正在编辑的字段 |
| `version_conflict` | `expectedUpdatedAt` 对不上 | 当前内容、`updatedAt` |

其他规则错误照常返回 `store.Error` 的中文信息，没有 code。

## 成功标准

- 档位切换后，客户端重新列出的工具和档位对照表一致；越权调用返回 `permission_denied`；
- AI 改完后，界面立即出现标记；用户在界面上再改一次，标记消失；
- 编辑器有焦点时，AI 改这一条的备注被拒绝，编辑器里的内容和光标都不受影响；
- 迁移 12 的升级测试（`TestOpenUpgradesVersion12`）：原有表的行数和索引不变，`activity` 表存在，旧版本程序拒绝打开结构版本 13。

## 回滚点

迁移只是新建表；不想要留痕时可以关闭 MCP，表留着不影响任何功能。
