# 03 读合同：口径、体量、说明、枚举

状态：`[partial]`：已实现，等用户验收（见 [实施报告](./09-implementation-report.md)）

## 目标

AI 从工具读到的东西只有一个意思、不超量、不重复读，传错参数的机会更少。

## 1. 「可以开始」只留一个口径

### 现状

| 出处 | 意思 |
|---|---|
| `docs/product.md`、`guide/concepts.md`、界面总览、`store.Overview.Ready`（`internal/store/overview.go:124`） | **有前置**、而且前置都做完了的待办 |
| `get_project` 的工具描述（`internal/mcp/tools_read.go:548`） | 「可以开始（前置都做完了的待办）」，读起来像是所有能做的待办 |
| `start_next` 提示词（`internal/mcp/prompts.go:134`） | 所有没被前置挡住的待办，**包括没有前置的** |

一个全是普通待办的项目，`get_project` 的 `ready` 是空的，AI 会回答「没有可以开始的」；`start_next` 却列出一堆。

### 做法

产品口径不动。给 AI 两个名字清楚的东西：

- **可以开始**（`ready`）：保持产品口径，描述改成「等过前置、现在前置都做完了的待办」；
- **没被挡住的待办**（`unblocked`）：所有待办里，没有未完成前置的，按队列顺序。`ready` 是它的子集。

具体改动：

- `internal/mcp` 里新增一个函数算 `unblocked`，`get_project` 和 `start_next` 都用它，不各写一遍；
- `get_project` 返回里新增 `unblocked`（最多 30 条）和 `unblockedTotal`；`ready` 留着，每条 `unblocked` 上用 `ready: true` 标出属于「可以开始」的；
- `start_next` 的文字改成「没被挡住的待办（★ 是前置刚做完、可以开始的）」，★ 的排在前面；
- `guide/concepts.md` 的「可以开始」一行补一句：「想知道现在能做哪些，看 `get_project` 的 `unblocked`」；`guide/workflow.md` 同步。

## 2. 列表体量

### 现状

- `list_items` 每页 200 条（`tools_read.go:21`），每条都带 `typeLabel`、`statusLabel`、`projectId`、`moduleId`、`updatedAt`、三个时间和 `aiChange`（`views.go:71-97`）。评审估算一页约 2 万 token，没有实测；
- `get_project` 的 `doing`、`ready`、`scheduled` 不限条数（`tools_read.go:224`）；`get_context` 的 `doing`、`due` 不限条数；
- SDK 把同一份 JSON 既放进 `structuredContent` 又放进文字内容（规范推荐的兼容做法）。原计划写的是「简短的文字摘要」，和实际不符。

### 做法

**先量**：写一个测试，造一个 200 条的项目（中文标题 15～30 字，带模块、三层子改进点、部分有前置和时间），打印每个读工具返回的字节数。把结果记进实施报告，再按它定下面的数字。

- 列表里的条目换成精简的 `ItemLine`：`id`、`title`、`type`、`status`、`parentId`、`depth`、`module`（名称）、`hasNote`、`hasLink`、`due`、`scheduledAt`（只在定时的条目上）、`prerequisites`。去掉两个中文名字段、`projectId`、`moduleId`、`updatedAt`、开始和完成时间、`aiChange`。用在 `list_items`、`get_project`、`get_context`、`search`；跨项目的列表（`get_context`、`search`）保留 `where`；
- 完整的 `ItemView` 只用在 `get_item` 和写工具的返回里；
- `list_items`：默认每页 80 条，新增 `limit` 参数（1～200）。目标是默认一页不超过 24 KB；量出来超了就再降默认值；
- `get_project` 的 `doing`、`scheduled` 各最多 30 条，`get_context` 的 `doing` 最多 50 条、`due` 最多 30 条，超出的给总数字段（`doingTotal` 这类），AI 用 `list_items` 看全部；
- 文字内容保持 SDK 默认，不自己写摘要（会让不认 `structuredContent` 的客户端丢数据）。把原计划 [02-tools.md](../2026-12-11-mcp/02-tools.md) 和 `docs/api.md` 里「简短的文字摘要」改成实际的说法。验收时看 Claude Code、Codex 实际把哪一份给模型；如果两份都算，再回来决定。

## 3. 说明按需读

### 现状

同一套规矩出现三次：`Instructions`（连接时）、`get_context` 的 `guide` 字段（每次调用）、`get_guide`（五个主题全文，约 180 行）。`Instructions` 第 1 条和 `get_context` 都写着「第一次使用时调用 get_guide 读完整说明」。AI 没有跨对话的记忆，每次对话都是第一次。

### 做法

三层都留着（有的 AI 软件不把 `Instructions` 放进提示词，`get_context` 的那一段是它们的兜底），只改「什么时候读全文」：

- `Instructions` 第 1 条改成：「先调用 get_context，传入你的工作目录。日常使用看这几条规矩就够；被问到设计理念，或者要拆分、设前置、移动、不确定规则时，再用 get_guide 读对应的主题。」；
- `get_context` 的 `guide` 字段同样改成按需；
- `get_guide` 不带 `topic` 时返回**目录**：每个主题一句话加「什么时候读」，不再返回全文；`topic: "all"` 返回全文；
- `guide/tools.md` 和 `get_guide` 的工具描述跟着改。

## 4. 枚举进 schema

### 现状

状态、类型、阶段、`place`、`noteMode`、`descriptionMode`、`topic` 都是自由字符串，取值只写在参数描述里。SDK 从结构体标签生成 schema，标签只能写描述。

### 做法

- 注册工具时先用 SDK 用的 `jsonschema` 包从输入结构体生成 schema，再按一张表给对应的属性填 `enum`，然后作为 `Tool.InputSchema` 传进去；
- 这张表是唯一出处：状态、类型、阶段的取值从 `store` 的常量来（`set_item_status` 的 `status` 另加 `reopen`）；数组参数（`list_items` 的 `status`、`type`）填在 `items` 上；嵌套的（`create_items` 的 `items[].type`、`items[].status`）也填上；
- 用指针表示「可以不传」的字段（`update_item` 的 `type`），生成的 schema 类型可能含 `null`：枚举里要不要加 `null` 以生成结果为准，测试覆盖「不传这个字段仍然合法」；
- 参数描述里的中文对照保留（枚举只约束取值，不解释意思）；
- `TestMCPGuideMatchesTheStore` 加一项：schema 里的枚举和 `store` 的常量一致。

## 涉及文件

| 文件 | 改动 |
|---|---|
| `internal/mcp/views.go` | `ItemLine`；`ItemView` 只留给单条 |
| `internal/mcp/tools_read.go` | `unblocked`；条数上限和总数字段；`limit`；`get_guide` 的目录 |
| `internal/mcp/prompts.go` | `start_next` 用同一个 `unblocked` |
| `internal/mcp/server.go` | `addTool` 里生成并补全 schema；枚举表 |
| `internal/mcp/guide.go`、`guide/*.md` | `Instructions` 第 1 条、目录、概念和用法的措辞 |
| `docs/api.md`、原计划 `02-tools.md` | 合同里的字段、页大小、文字内容的说法 |

## 成功标准

- 一个只有普通待办的项目：`get_project` 的 `ready` 为空、`unblocked` 有内容；`start_next` 列出的条目和 `unblocked` 的 id 一致；
- 一个待办的前置刚做完：它在 `ready` 里，在 `unblocked` 里带 `ready: true`，在 `start_next` 里带 ★；
- 200 条的项目：`list_items` 默认一页 80 条、不超过 24 KB，`nextCursor` 能翻完，各页拼起来的顺序和队列一致；`limit: 200` 一次返回全部；
- `get_guide` 不带参数返回的是目录，五个主题名都在里面；`topic: "all"` 和原来的全文一致；
- `tools/list` 返回的 schema 里，上面列的每个参数都有 `enum`；传一个不在枚举里的值，调用在进处理函数之前就被拒绝，错误里列出合法取值；
- 不传可选的枚举参数，调用照常成功。

## 失败分支和回滚点

- 给 schema 补 `enum` 和 SDK 的输入校验冲突（比如指针字段）：这个字段先不加枚举，保留描述，记进实施报告；
- AI 软件因为字段变少答错（比如需要 `updatedAt` 才能替换备注）：`updatedAt` 只在 `get_item` 和写工具的返回里给，`update_item` 的描述已经写了「先用 get_item」，不回退；
- 四个小节互不依赖，各自一个提交，可以单独回滚。

## 待实施时确认

- 用 context7 核对 `github.com/google/jsonschema-go` 的 `For` 和 `Schema.Enum` 写法，以及 go-sdk v1.9.1 对自带 `InputSchema` 的工具还会不会做输入校验；
- Claude Code 的 MCP 输出上限（评审时记得是默认 25k token、超过 10k 提示，没有核实）：查官方文档，把 24 KB 这个目标对一下。
