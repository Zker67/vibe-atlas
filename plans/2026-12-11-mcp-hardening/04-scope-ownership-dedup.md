# 04 写入范围、对话归属、查重

状态：`[partial]`：已实现，等用户验收（见 [实施报告](./09-implementation-report.md)）

## 目标

三处护栏和提示，都不改变「进度由用户掌控」：

1. 用户可以让 AI 只能写它所在文件夹对应的项目；
2. 同时开着几个对话时，每个对话知道哪些条目是自己在做的；
3. AI 不会把同一件事记两遍。

依赖：[01](./01-connection.md) 的转接请求头，[02](./02-atomic-writes.md) 的事务。

## 1. 写入范围

### 现状

权限只有全局的三档（`internal/mcp/tier.go`）。在项目 A 的目录里工作的 AI，可以改任何组织的任何项目。

### 做法

- 新设置 `mcpScope`，两个取值：
  - `all`「全部项目」（默认，和现在一样）；
  - `folder`「只限当前文件夹的项目」；
- `folder` 时，写工具只能动**转接所在的工作目录匹配到的项目**，以及这个项目所在组织的杂务。读工具不受影响；
- 工作目录取转接进程自己的（请求头 `X-Vibe-Atlas-Cwd`，转接启动时取的），**不取** `get_context` 的 `cwd` 参数（那是 AI 自己填的）；
- 没有匹配到项目（目录没绑定、直连 HTTP 没有这个请求头）时，`folder` 下所有写入都被拒绝；
- 被拒绝时返回 `permission_denied`，附带 `scope`、匹配到的项目（或「没有匹配」）、目标项目，文字写明「请用户到 设置 → AI 接入 把写入范围改成全部项目，或者在目标项目的文件夹里打开对话」；
- 检查写在一个地方：`call` 上一个方法，传入这次要写的项目 id（`move_items` 跨项目时源和目标都要传）。每个写工具在定位到目标后调用它；
- `get_context` 返回里加 `scope`、`scopeLabel` 和 `writable`（这次连接能写的项目，`all` 时不给）；
- `Instructions` 不改；`guide/tools.md` 的「三种固定错误」里给 `permission_denied` 补上范围这种情况。

接进程序和界面：

- `Service.SetScope`；`mcp_host.go` 的 `applyMCP` 读设置；绑定方法 `SetMCPScope(scope)`，`Settings` 加 `mcpScope`；
- 设置 → AI 接入：权限下面加一行「写入范围」，两个选项，只在权限是「可改内容」或「完全」时可选。选项下面一句话说明它是护栏（防 AI 走错项目），不是安全边界。说明性的文字按项目惯例收进提示，不铺在页面上；
- 视觉效果交给用户在真实窗口里看。

这是护栏，不是安全边界：本机上能读到 `mcp.json` 的程序本来就能带任意请求头直连。文档里写明。

## 2. 这次对话在做的

### 现状

`get_context` 的 `doing` 是所有组织的进行中，不分是谁的（`internal/mcp/tools_read.go:85-89`）。`wrap_up` 问的也是全部进行中的哪些可以标完成（`prompts.go:203-218`）。用户同时开几个对话时，每个对话看到的都一样。

`ai_changes.session` 在 01 之后表示一个转接进程。同一个 AI 对话第二天接着聊（`claude --resume`）是新的转接进程，`wrap_up` 看不到昨天的改动。

### 做法

**数据**：迁移 13（结构版本 13 → 14）：

```sql
ALTER TABLE ai_changes ADD COLUMN agent_session TEXT NOT NULL DEFAULT '';
CREATE INDEX ai_changes_by_agent_session ON ai_changes (agent_session, id) WHERE agent_session <> '';
```

- `agent_session` 存 AI 对话的链接（`claude-session:<id>` 这类，来自请求头 `X-Vibe-Atlas-Agent-Session`），拿不到时为空；
- `session`（转接进程）继续用来给改动记录页分组和「撤回这次会话」，含义不变；
- `AIChangeDraft`、`AIChangeFilter`、`AIChangeEntry` 各加一个字段。

**「我的」怎么判断**：一条进行中的改进点满足下面任意一条，就算这次对话在做的：

1. 它的链接（deeplink）就是这次对话的链接；
2. 这次对话改过它（`ai_changes` 里有 `agent_session` 等于这次对话、没被撤回的记录；拿不到对话链接时，用 `session` 等于这次转接的记录）。

**用在哪**：

- `get_context`：`doing` 里属于这次对话的带 `mine: true`，并排在前面；
- `wrap_up`：
  - 改动清单按对话取（有 `agent_session` 时用它，否则用 `session`），接着聊的对话能看到之前的改动；
  - 「现在进行中的」拆成两段：「这次对话在做的」和「其他进行中的」。问用户哪些可以标完成时，只问第一段；第一段为空时保持现在的问法；
- `start_next` 第 4 步（用 `linkSession` 链接对话）不变，它正是第 1 条判断的来源。

不做的：不给条目加「归属」字段，不在界面上显示「哪个对话在做」（链接本身已经显示成对话名）。

## 3. 记之前查重

### 现状

`create_items` 不看已有的条目（`tools_write.go:183-247`）。几个对话各自发现同一个问题，或者连接中断后 AI 重试，都会记出重复的。

### 做法

在 `create_items` 的事务里、新建之前，拿这批的每个标题和**同一个项目里没完成的**条目比：

- 标题归一化：去掉首尾空白，英文字母转小写，连续空白并成一个，去掉句末的标点；
- **完全相同**（归一化后相等，而且上级相同）：整批不建，返回固定错误码 `duplicate`，列出每一条撞上的已有条目（id、标题、状态）。文字写明「如果确实是另一件事，改一下标题，或者这一条加 `allowDuplicate: true`」；
- **相近**（一个包含另一个，而且较短的那个不少于 6 个字）：照常新建，返回里给这条附上 `similar`（最多 3 条已有的：id、标题、状态），由 AI 告诉用户；
- 同一批里两条标题完全相同、上级也相同：同样按重复处理；
- 已完成的条目不参与比较（同一个问题再次出现是正常的）；
- `newItemIn` 加 `allowDuplicate`（默认 `false`）；
- 这个限制只对 MCP 生效，界面和快速记录不受影响；
- 错误码表从三种变成四种：`errors.go` 加 `CodeDuplicate`，`guide/tools.md` 加一行「怎么办：告诉用户已经有这一条；要补充内容就用 `update_item` 追加到已有的那条」；
- `guide/workflow.md`「做事时」加一句：记之前先 `search` 一下。

## 涉及文件

| 文件 | 改动 |
|---|---|
| `internal/store/store.go` | 迁移 13，`schemaVersion = 14` |
| `internal/store/ai_changes.go`、`ai_undo.go` | `agent_session` 的读写和筛选 |
| `internal/mcp/server.go`、`tier.go` | `SetScope`、`call` 上的范围检查 |
| `internal/mcp/tools_write.go` | 8 个写工具调用范围检查；记录带 `agent_session`；`create_items` 查重 |
| `internal/mcp/tools_read.go`、`prompts.go` | `scope`、`writable`、`mine`；`wrap_up` 分段 |
| `internal/mcp/errors.go`、`guide/tools.md`、`guide/workflow.md` | `duplicate`；范围的说明 |
| `mcp_host.go`、`atlas.go` | `mcpScope` 设置、`SetMCPScope`、`Settings.mcpScope` |
| `src/components/app/settings-ai.tsx`、`src/mygo.ts`（生成） | 「写入范围」一行 |

## 成功标准

**范围**

- `folder` 下，转接的工作目录在项目 A 里：写 A 成功，写 A 所在组织的杂务成功，写 B 返回 `permission_denied` 并带着 A 和 B 的名字；
- 矩阵测试：8 个写工具各自对范围外的项目调用一次，全部被拒，数据没有变化（保证没有工具漏掉检查）；
- `move_items` 从 A 移到 B：被拒；
- 直连 HTTP（没有工作目录）在 `folder` 下：所有写入被拒，读照常；
- `get_context` 传一个指向 B 的 `cwd` 参数：`matchedProject` 是 B，但能写的仍然只有 A；
- 范围从 `folder` 改回 `all` 后立即生效，不用重连。

**归属**

- 两个带不同对话链接的连接各自把一条标成进行中：各自的 `get_context` 里自己那条带 `mine` 并排在最前，另一条不带；
- 用 `linkSession` 链接过的进行中条目，即使这次对话没改过它的状态，也带 `mine`；
- 同一个对话链接、两个不同的转接 id（模拟第二天接着聊）：`wrap_up` 的清单里有第一个转接做的改动；
- 用户撤回了这次对话对某条的唯一一次改动、它也没有链接到这次对话：不再带 `mine`；
- 迁移 13 的升级测试：原有的 `ai_changes` 行都在，新列为空；旧版本程序拒绝打开结构版本 14。

**查重**

- 标题和已有的待办完全相同（大小写、首尾空白、句末标点不同也算）：返回 `duplicate`，整批都没建，错误里有已有条目的 id；
- 加 `allowDuplicate: true`：建成；
- 和已完成的条目同名：建成，没有提示；
- 标题包含已有条目的标题：建成，返回里有 `similar`；
- 同名但上级不同（不同父改进点下的「写测试」）：建成；
- 同一个 `create_items` 调用原样发两次（模拟重试）：第二次返回 `duplicate`。

## 失败分支和回滚点

- 「相近」的判断误报太多（验收时 AI 老是提示无关的条目）：只保留「完全相同」的拒绝，去掉 `similar`；
- 范围检查让常见流程走不通（比如在项目文件夹外开的通用对话）：这正是 `all` 的用途，默认值不变；
- 三个小节各自一个提交。迁移 13 跟着第 2 节；回滚第 2 节的代码不用回滚数据（多出来的一列留着不影响）。

## 待实施时确认

- Codex 不给 MCP 服务传对话 id（[原实施报告](../2026-12-11-mcp/09-implementation-report.md#验证结果-1)）：Codex 下「我的」只能靠转接 id 那一条，接着聊时看不到之前的改动。这个限制写进 `docs/product.md`；
- 实施前再核对一次本机正式版和开发版的数据文件结构版本：如果都还是 12，迁移 13 照常新增（不把这一列并回迁移 12，因为那个提交已经推送）。
