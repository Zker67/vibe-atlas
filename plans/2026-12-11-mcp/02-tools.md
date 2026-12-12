# 02 工具合同

状态：`[partial]`：已实现，见 [09-implementation-report.md](./09-implementation-report.md)

## 目标

工具按 AI 要做的事来设计，不把 `Atlas` 现有的 60 多个绑定方法逐个暴露。数量控制在 15 个左右，降低 AI 选错工具的概率，也省上下文。

## 通用约定

- **命名**：`snake_case`，动词开头；工具名不加 `atlas_` 前缀，客户端会自动加上服务名作为命名空间。
- **枚举**：参数和返回都用英文枚举值（`todo` / `doing` / `scheduled` / `done`，`improve` / `bug` / `feature`，`planning` / `developing` / `testing` / `live` / `paused` / `finished`）。返回里同时带中文名字段 `statusLabel`、`typeLabel`、`stageLabel`，方便 AI 用用户熟悉的词回答。
- **定位项目**：凡是要传项目的地方，都接受 `project`，可以是 id（数字）、名称（不区分大小写），也可以是本机路径（匹配项目绑定的文件夹）。找不到时返回错误，并附上最接近的 3 个项目名。名称在不同组织重名时（规则上不会发生，因为名称跨组织唯一），返回错误让 AI 改用 id。杂务用 `chores` 或 `杂务` 加可选的 `org` 定位。
- **时间**：返回用 ISO 8601 本地时间字符串，再附毫秒字段；参数接受 ISO 8601 或毫秒。
- **返回格式**：同时给 `structuredContent`（JSON，带输出 schema）和一段简短的文字摘要（`content` 文本），兼容只读文字的客户端。（实际：文本内容是同一份 JSON，SDK 的默认做法，没有另写摘要；见 [加固计划 03](../2026-12-11-mcp-hardening/03-contract.md)。）
- **体量**：列表默认不带备注；`get_item` 的备注超过 20000 字时截断，并给出 `noteTruncated: true` 和总长度；列表默认每页 200 条，用 `cursor` 翻页。（已改：列表用精简的 `ItemLine`，`list_items` 默认每页 80 条、`limit` 最多 200；见 [加固计划 03](../2026-12-11-mcp-hardening/03-contract.md)。）
- **错误**：规则不满足时，`store.Error` 的中文信息原样作为工具错误返回（`isError: true`），AI 能看懂并自己修正；权限不够、正在编辑、版本冲突这三类错误有固定的 `code`（见 [04](./04-safety.md)）。
- **注解**：读工具设 `readOnlyHint: true`；`trash_items` 设 `destructiveHint: true`；其他写工具设 `destructiveHint: false`、`idempotentHint` 按实际情况设置。
- **档位**：每个工具标出最低档位。服务只注册当前档位允许的工具，档位变了就发 `tools/list_changed`；处理函数里再检查一遍档位（双重保险）。

## 读工具（档位「只读」及以上）

| 工具 | 参数 | 返回 | 对应 Atlas |
|---|---|---|---|
| `get_context` | `cwd?`：AI 当前工作目录 | `guideSummary`（几行说明，提醒先读 `get_guide`）；`currentOrg`；`orgs`（名称和项目数）；`matchedProject`（`cwd` 和项目文件夹相同，或在文件夹里面时匹配，取最深的一个；没有匹配为 `null`）；`openProject`（界面上当前打开的项目）；`doing`（所有组织的进行中，带「组织 › 项目」）；`due`（已到点的定时项）；`tier`（当前档位，以及能用和不能用的工具） | `Settings`、`Orgs`、`Projects`、`AllItems`、`DueItems` |
| `list_projects` | `org?`、`stage?`、`includeFinished?`（默认 `false`） | 项目列表：id、名称、组织、阶段、文件夹、各状态的数量、最近改动时间；杂务单独标 `kind: "chores"` | `Projects`、`ProjectActivity` |
| `get_project` | `project` | 项目说明（Markdown）、阶段和阶段历程、模块（带各状态数量）、总览摘要：`doing`、`ready`（可以开始）、`scheduled`、最近完成的 10 条、类型分布 | `Projects`、`Modules`、`Overview` |
| `list_items` | `project`、`status?[]`、`type?[]`、`module?`、`tree?`（默认 `true`）、`cursor?` | 改进点（不带备注）：id、标题、类型、状态、模块、上级、子改进点、前置 id、deeplink、开始、完成、定时时间；`tree=true` 时按树嵌套返回，顺序和队列一致 | `Items`、`Deps` |
| `get_item` | `id` | 完整的一条：备注（`image:` 换成本机路径，附件也换成路径，复用 `CopyItem` 的转换逻辑）、子改进点（标题和状态）、前置、后续、所在项目和模块、`updatedAt`（写操作用它做版本号）、最近一次 AI 改动 | `Items`、`Deps` + 转换函数 |
| `search` | `query`、`org?`、`limit?`（默认 30） | 标题命中加备注命中（带片段），每条带「组织 › 项目」 | `AllItems`、`SearchNotes` |
| `get_guide` | `topic?`：`philosophy` / `concepts` / `rules` / `workflow` / `tools`，不填就返回全部 | 说明正文（Markdown），见 [03](./03-guide.md) | 内嵌文件 |

## 写工具

| 工具 | 最低档位 | 参数 | 行为 | 对应 Atlas |
|---|---|---|---|---|
| `create_items` | 可改内容 | `project`；`items[]`：`title`、`type?`、`module?`（名称或 id，不存在时由 `createModule?: true` 决定是否新建）、`note?`、`deeplink?`、`parent?`（已有条目的 id，或本批里的序号 `@0`）、`status?` | 一次最多 50 条，放在一个事务里，失败时整批都不建。档位是「可改内容」时 `status` 只能是 `todo`；`doing` / `done` / `scheduled` 要「完全」档位，`scheduled` 还必须带 `scheduledAt` | `CreateItem`、`CreateModule`、`MoveItem`（`inside`） |
| `update_item` | 可改内容 | `id`；`title?`、`type?`、`module?`、`deeplink?`；`note?` 加 `noteMode?`（`append` 默认 / `replace`）；`expectedUpdatedAt?` | `noteMode=replace` 时必须带 `expectedUpdatedAt`；追加时在原备注后空一行接上。这条正在被用户编辑时，拒绝改备注 | `SetItemTitle`、`SetItemType`、`SetItemModule`、`SetItemNote`、`SetItemDeeplink` |
| `set_item_status` | 完全 | `ids[]`（最多 50 条）、`status`（`todo` / `doing` / `done` / `scheduled` / `reopen`）、`scheduledAt?` | 规则沿用界面：带着完成和撤回、开始和完成时间、定时必须带时间、`reopen` 回到完成前的状态；切走 `scheduled` 时关闭通知 | `SetItemStatus`、`ReopenItem`、`ScheduleItems` |
| `update_project` | 可改内容（说明）/ 完全（阶段、名称） | `project`；`description?` 加 `descriptionMode?`（`append` / `replace`）、`expectedUpdatedAt?`；`stage?`；`name?` | 杂务没有阶段，传 `stage` 时报错；替换说明时必须带 `expectedUpdatedAt` | `SetProjectDescription`、`SetProjectStage`、`RenameProject` |
| `create_module` | 可改内容 | `project`、`name` | 重名时原样返回已有的模块，不报错 | `CreateModule`、`Modules` |
| `link_items` | 可改内容 | `before`（前置）、`after`（后续）、`remove?` | 加或删前置；同项目、不能绕圈，这些规则由 store 检查 | `AddDep`、`RemoveDep` |
| `move_items` | 可改内容 | `ids[]`；`project?`（移到其他项目）或 `anchor` 加 `place`（`before` / `after` / `inside`） | 二选一；移到其他项目时连同子孙一起移 | `MoveItemsToProject`、`MoveItem` |
| `trash_items` | 完全 | `ids[]`（最多 50 条） | 移进回收站（子改进点上移），返回批次号；用户在回收站里能恢复 | `TrashItems` |

**不提供的**：彻底删除和清空回收站、删除项目或组织、新建或编辑组织、项目移到别的组织、图标、绑定文件夹、流程图位置、所有设置。新建项目也不在第一期，因为项目需要人决定名称、组织和文件夹；需要时让 AI 提示用户在界面上建。

## 档位和工具对照

| 档位 | 能用的工具 |
|---|---|
| 关闭（默认） | 不监听 |
| 只读 | 7 个读工具 |
| 可改内容 | 读工具 + `create_items`（只能建成待办）、`update_item`、`update_project`（只能改说明）、`create_module`、`link_items`、`move_items` |
| 完全 | 全部 15 个 |

## 成功标准

- 每个工具都有输入和输出的 JSON schema，参数描述用中文写清业务含义（写法见 [03](./03-guide.md)）；
- 每个工具在 `internal/mcp` 的集成测试里至少覆盖：正常流程、规则被拒、档位不够；
- 工具改动后，界面不用手动刷新就能看到（`Changed` 事件）。

## 待实施时确认

- `Atlas` 现有的批量方法是否都在一个事务里。`create_items` 带父子关系时要新增 `store.CreateItems`，在一个事务里建好整棵树，不在 MCP 层逐条调用；
- `get_context` 的路径匹配：Windows 不区分大小写，统一斜杠，去掉末尾分隔符；macOS 按系统规则处理。
