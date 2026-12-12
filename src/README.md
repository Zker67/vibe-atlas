# src — 前端

React 19 + TypeScript + Tailwind CSS 4 + shadcn/ui，由 Vite 构建，跑在 MyGo 的 WebView2 窗口里。两个窗口加载同一个页面：

| 地址 | 窗口 | 入口 |
|---|---|---|
| `/` | 主窗口 | `main-app.tsx` |
| `/capture` | 快速记录小窗 | `capture-app.tsx` |

`main.tsx` 按地址只加载对应窗口的代码，小窗不加载编辑器等主窗口的代码。

## 目录

| 路径 | 内容 |
|---|---|
| `assets/app-icon.png` | 顶栏用的应用图标，由 `resources/icon.png` 裁掉透明边后缩到 128px；换图标时一起更新 |
| `mygo.ts` | `bun run generate` 生成的 Go 端客户端（方法、类型、事件），不要手改 |
| `state/atlas.ts` | 主窗口的数据和操作：加载（改进点和前置一起读）、跟随 `changed` 事件刷新、筛选、各种修改；前置（`addDep`、`removeDep`）；回收站（删到回收站并提示撤销、`Ctrl+Z`、恢复、彻底删除）；`captureInto`（队列分组的 `+`：按当前项目、模块筛选和分组状态呼出快速记录） |
| `state/sessions.ts` | 会话链接对应的会话：显示时几条一起向 Go 查名字，过一会儿、窗口回到前台、换了会话来源时重新查；刚选中的会话直接记住 |
| `state/updates.ts` | 检查更新的状态：跟随 `updateChanged`，手动检查、去更新、「稍后」（本次运行不再提示这个版本）；自动检查的方式存在设置里，见设置 → 更新 |
| `state/sidebar.ts` | 侧栏是否收起成图标窄栏，记在本机（`localStorage`）；`toggleSidebar` 给顶栏按钮和 `Ctrl+\` 用 |
| `state/dialogs.ts` | 改名、确认、设置（含当前分页）、使用说明（含打开时的章节）四种对话框和命令面板的开关 |
| `components/app/` | 业务组件：`title-bar`（自建顶栏，正中是搜索按钮）、`command-palette`（`Ctrl+K` 命令面板，连同拼音库第一次打开时才加载）、`project-header`（队列列顶部的项目栏 `ProjectBar` 和筛选栏 `QueueFilters`）、`sidebar`、`queue`、`item-detail`、`selection-detail`（多选时的详情面板）、`overview`、`settings-dialog`（分页设置）、`storage-card`（设置 → 数据 的存储空间）、`help-dialog`（使用说明）、`side-nav`（这两个弹窗共用的左侧导航）、`dialogs`（确认弹窗，一句话说明之外可以带列表 `body`）、`bullets`（设置卡片和确认框里一条一件事的小字列表）、`session-picker`（选择本机会话，详情面板和快速记录小窗共用）、`agent-icon`（Claude、Codex、Gemini、codeg 的标志）、`trash`（回收站视图）、`projects-board`（「全部项目」页：阶段分布、改进点概况、近 28 天柱状图、按阶段分组的项目卡片）、`board-items`（「全部项目」页的「全部改进点」：跨项目的进行中 / 待办 / 已完成清单）、`delete-button`（详情面板的删除按钮，按住 `Shift` 变成彻底删除）、`project-dialog`（新建 / 编辑项目弹窗 `ProjectDialog`：图标、名称、文件夹、阶段；新建 / 编辑模块弹窗 `ModuleDialog`：图标、名称）、`icon-picker`（选图标：自动 / 默认、内置图标、Emoji、图片；`IconPopover` 是贴着触发处、按可用高度伸缩的弹层，侧栏点图标和项目弹窗用）、`entity-icon`（按取值画项目和模块的图标，`ProjectIcon`、`ModuleIcon`）、`dep-field`（详情里的「前置」「后续」两行和搜索列表）、`stage`（项目阶段：项目栏的阶段标签 `StageButton`，项目菜单和侧栏右键菜单的「阶段」子菜单）、`page-menu`（主窗口的文字右键菜单，也替图片菜单画出来），以及几个小部件 |
| `components/flow/` | 流程图（自建画布，不用画布库），只在第一次切到「流程图」时加载：`flow-view`（入口，和队列一样左边画布、右边详情）、`flow-board`（视口、指针手势、连线和吸附、右键菜单、新建框、工具栏、操作说明、缩放条、按键）、`flow-node`（卡片：上级和它的子改进点）、`flow-store`（存过的位置、撤回历史、「显示已完成」和操作说明的开关、每个项目的平移缩放） |
| `components/wallpaper/` | 主窗口背后的背景图片，只在主窗口显示图片时加载，见 [README](./components/wallpaper/README.md) |
| `components/editor/` | Markdown 即时预览编辑器：`live-preview.ts` 负责渲染，`markdown-editor.tsx` 是 React 组件；`format.ts` 是格式命令（快捷键和工具栏共用），`format-toolbar.tsx` 是划词后浮出的工具栏，`images.ts` 负责图片的粘贴、拖入和卡片（含网络图片的占位卡片），`attachments.ts` 是文件附件的卡片、粘贴和拖入，`tables.ts` 渲染表格、`table-model.ts` 是表格的解析、对齐和 `Tab` / `Enter` 命令，`image-viewer.tsx` 是大图预览（点图片时才加载），`picture-menu.ts` 是图片和网络图片的右键菜单 |
| `components/ui/` | shadcn/ui 生成的基础组件，尽量不改 |
| `lib/` | `api`（调用与报错提示）、`keys`（输入法、快捷键）、`search`（命令面板的匹配和打分：拼音、高亮）、`time`、`theme`、`labels`（类型、状态和阶段的文案、图标、颜色；AI 接入的权限档位 `TIERS` 和各档能做的事 `MCP_ABILITIES`，和 `internal/mcp/tier.go` 保持一致）、`debounce`、`tree`（子改进点建树、队列分区和排版、本地应用移动）、`session-link`（认出会话链接，只看格式）、`purge-key`（彻底删除的修饰键 `Shift`，按住时界面跟着变）、`page-menu`（页面自己的右键菜单：在哪里弹、弹什么，小窗里没有）、`icons`（项目和模块图标的取值解析、内置图标表和常用 emoji）、`deps`（前置的索引、等待中、绕圈判断、可选的候选、移动会断开几条）、`flow/`（流程图的纯计算：`geometry` 视口、曲线、对齐和吸附，`layout` 合成卡片和分层排布，`history` 撤回历史，只被 `components/flow/` 引用） |

## 约定

- 所有数据都在 Go 端；前端只缓存当前显示的内容，修改后用 Go 返回的结果更新，并在收到 `changed` 事件时重新读取。
- 调用 Go 出错时：对话框和输入框里的错误就地显示，其他操作用 toast 提示。
- 单键快捷键只在没有输入框获得焦点、也没有弹窗时生效；处理 Enter、Esc 前先用 `isComposing` 排除输入法正在选词的情况。
- 颜色只用主题变量（`index.css`），亮暗两种主题都要能看。视觉风格参照 Next-AIGC 的「暗场 + 信号光」：主窗口分底层框架（`.app-frame`：顶栏、侧栏）和浮起的内容面板（`.app-panel`），内容区不铺图案；弹窗用 `bg-popover` 近实底；类型标签用 `.signal-chip`（`--chip` 由 `lib/labels.ts` 给出）；数量和时间用 `.meta-mono`。
- 字体和字重：英文、数字用 Geist，中文用内置的 Noto Sans SC（`index.css` 的 `--font-sans`）。正文 400（默认），标签和按钮 `font-medium`，标题 `font-semibold`，不用 `font-bold`。
- 耗性能的效果只写在 `html[data-wallpaper]` 下，或者放进 `components/wallpaper/` 按需加载；快速记录小窗不能引用它们。
