# 增强新增体验：分组 `+`、小窗切换组织和状态、队列输入框写详情

状态：`[partial]`：随 0.9.5 发布，`go vet` / `go test` / `typecheck` / `lint` / `build` / 打包后冒烟测试通过，等用户在真实窗口验收

## 用户原话

> 增强新增体验
> 每一个类别的最右边会有新增按钮（附图：队列的「已完成 33」分组标题）
> 会新增到当前项目的当前类别下
> 打开快捷键新增窗口来进行新增
> 然后快捷键新增那里应该是会显示和允许切换组织的
> 然后中间列最下方的新增
> 也增加 shift + enter 能够输入详情的功能
> 但视觉显示和功能性上要现代化的做好

## 理解与假设

- 「类别」指队列的状态分组：进行中、待办、已完成。「当前类别下」即按这个状态新建；队列正按某个模块筛选时，顺带预设这个模块。
- 小窗原本没有状态，要能看出从哪个分组进来、也能改，所以标题一行加状态。
- 组织在小窗里只切换，不新建（新建组织要图标等设置，放在主窗口）。

## 设计

### 队列分组的 `+`

- 分组标题行最右边一个小 `+`（淡色，悬停分组时变亮），提示「新增到「进行中」· 快速记录」。拖动中隐藏，位置让给落点提示。
- 点击调用新增的 `Atlas.OpenCapture(projectId, moduleId, status)`：Go 端查项目所属组织，以 `asked: true` 的 `captureShown` 呼出小窗。
- 已完成分组没有条目时整块不显示（原有规则），因此也没有 `+`。

### 快速记录小窗

- 只有一个组织时底栏不显示组织、`Ctrl+O` 不起作用（用户补充：「如果只有一个组织，则不需要显示那部分」）；有多个时底栏是「组织 › 项目 / 模块」，组织按钮 `Ctrl+O` 打开可搜索的列表（复用 `Picker`，`onCreate` 改为可选，无则不出现「新建」）。切组织只影响小窗：列出那个组织的项目，取第一个，模块回到未分类。
- 组织没有项目时的空状态（`NoProject`）也带组织按钮和 `Ctrl+O`，能切回去；占位文字写明是哪个组织。
- 标题一行右端是状态胶囊：待办淡色，进行中 / 完成用 `.signal-chip` 和状态色，点击依次切换；保存后保持。
- `captureShown`：`asked` 为真时项目、模块、状态都用传来的，压过草稿的位置（草稿文字保留）；否则沿用原逻辑，全新开始时状态回到待办。
- 保存提示在非待办时多一段「· 进行中」/「· 完成」。

### 队列底部输入框

- 卡片从一行改成可展开的一列：标题行 + 详情（Markdown 备注、deeplink、可选「选择会话」弹层、底栏提示）。
- 按键：`Shift+Enter` 展开 / 跳到备注；备注里 `Ctrl+Enter` 保存、`Esc` 回标题（空则收起）；链接里 `Enter` 保存；`Ctrl+L` 选择会话；标题里 `Enter` 连详情一起保存。点到别处时空的详情收起。
- 标题行右边加笔记按钮（悬停或聚焦时出现，展开时常亮），提示 `Shift+Enter`。
- 展开时卡片加阴影，详情从下往上淡入；备注区最高 `min(40vh, 20rem)`，图片缩小，同快速记录小窗。
- 草稿备注注册为页面的 `globalThis.atlasDraftNote`，存储清理同时问两个窗口，避免把还没保存的截图清掉。

### 数据

- `store.NewItem` 加可选 `Status`：`doing` 时 `started_at`、`done` 时 `done_at` 记为创建时刻；未知状态报错。
- `CaptureState` 加 `moduleId`、`status`、`asked`。

## 不变量

- 记录要快：快速记录小窗不新增任何启动时的加载（组织列表只是一次 `Orgs` 调用，和项目列表并行于呼出之后）。
- 人工驱动：状态仍是用户选的，只是在创建时就带上。
- 输入法：组字时的 `Enter` / `Esc` 不保存、不关闭。

## 实施清单

1. `internal/store/items.go`：`NewItem.Status`；`items_test.go` 加 `TestCreateItemWithStatus`。
2. `atlas.go`：`CaptureState` 新字段、`OpenCapture`；`app.go`：`showCaptureAt`；`storage.go`：`draftTexts` 问两个窗口。`bun run generate`。
3. `src/capture-app.tsx`：组织按钮和列表、状态胶囊、`asked` 处理、空状态切组织。
4. `src/state/atlas.ts`：`captureInto`、`createItem` 的 `extras`；`src/components/app/queue.tsx`：分组 `+`、`NewItemInput` 详情；`src/index.css`：`.draft-note`。
5. 使用说明的快捷键表；冒烟测试 `smoke_add.go`（报告 `sectionAdd`）。
6. 文档：`docs/product.md`、`docs/api.md`、`docs/operations.md`、`src/README.md`、`internal/store/README.md`、`plans/README.md`。

## 验收

- 自动：`go vet`、`go test`、`typecheck`、`lint`、`build`、打包后冒烟测试（`sectionAdd`：点「进行中」的 `+` 后小窗显示进行中、保存的条目是进行中且有开始时间、提示带「· 进行中」；小窗底栏显示组织，`Ctrl+O` 切到空组织显示它的空状态，再切回；队列输入框 `Shift+Enter` 展开详情，备注和链接经 `Ctrl+Enter` 一起保存，之后清空收起）。
- 用户在真实窗口里：分组 `+` 的位置、亮度和悬停；小窗底栏三段的宽度和截断、状态胶囊的颜色和动效；队列输入框展开的动画、阴影、备注区高度、会话弹层方向；亮暗两套主题。

## 回滚

前端回滚 `capture-app.tsx`、`queue.tsx`、`state/atlas.ts`、`index.css`；Go 端去掉 `OpenCapture` 和 `CaptureState` 新字段，`NewItem.Status` 不传时行为与原来一致，没有数据结构变化。
