# 删除动态背景

> 状态：`[partial]`：已实现，检查通过，等用户验收。

## 用户原话的意思

设置 → 外观里的「动态背景」（点阵网格 / 点阵信号）被 90% 不透明、32px 模糊的毛玻璃面板挡住，基本看不出来，却白占显卡、代码和依赖。彻底删掉；背景图片和毛玻璃保留。

## 目标

1. 删除动态背景的设置、界面、绑定、组件和依赖（`ogl`、React Bits 的 `DotGrid` / `PatternWaves`）。
2. 毛玻璃、条目悬停辉光、进行中圆点闪烁改为只在「显示背景图片」时生效（原来是「开了动态背景或显示背景图片」）。
3. 删除后语义不对的名字一起改：只剩背景图片的 `components/effects/`、`EffectsLayer`、`html[data-effects]` 改成以背景图片命名。

## 不变量

- 背景图片（选择、模糊、不透明度、大小、位置、显示开关、更换、移除）和毛玻璃、窗口整体透明度的行为不变。
- 快速记录小窗仍然不加载背景图片层、不用毛玻璃；背景图片层仍然只在显示图片时才加载。
- 不升数据文件的结构版本：旧版本的 Vibe Atlas 仍能打开数据文件。

## 实现清单

| 部分 | 内容 |
|---|---|
| Go | `atlas.go` 删 `Background` 类型和常量、`Settings.Effects` / `Settings.Background`、`keyEffects` / `keyBackground`、`effectsOn` / `background` / `SetEffects` / `setEffects` / `SetBackground` / `setBackground`；`look.go` 注释；`atlas_test.go` 删三个对应测试 |
| 旧设置 | `internal/store/store.go` 用已有的 `once`（一次性数据整理，不动结构版本）删掉 `settings` 表里的 `effects`、`background` 两行，加测试 |
| 绑定 | `bun run generate` 重新生成 `src/mygo.ts` |
| 前端 | 删 `src/components/react-bits/`（含 README、LICENSE）和 `.oxlintrc.json` 里针对它的覆盖；`src/components/effects/` 改为 `src/components/wallpaper/`，`effects-layer.tsx` 改为 `wallpaper-layer.tsx`（`WallpaperLayer`，只画背景图片）；`main-app.tsx` 的懒加载和 `useEffects` 改为背景图片；`lib/look.ts` 删 `decorated`，调用处直接用 `wallpaperShown`；`look-settings.tsx` 删「动态背景」卡片和相关文案；`index.css` 的 `html[data-effects]` 改为 `html[data-wallpaper]` |
| 依赖 | `bun remove ogl` |
| 冒烟测试 | `smoke.go` 的效果检查改为「默认背后什么都没有」，外观检查改用 `data-wallpaper`，并检查快速记录小窗没加载背景图片层 |
| 文档 | `docs/product.md`、`docs/api.md`、`docs/operations.md`、`docs/architecture/tech-stack.md`、`docs/architecture/project-structure.md`、`README.md`、`src/README.md`、`references/external-repos/` 里描述「当前使用」的地方；`docs/archive/dropped-ideas.md` 记一条 |

## 验收标准

- `bun run typecheck && bun run lint`、`CGO_ENABLED=0 go vet ./... && CGO_ENABLED=0 go test ./...`、`bun run build` 通过。
- 打包后冒烟测试（临时数据目录）通过。
- 全仓库（除 `plans/` 历史记录）搜不到 `DotGrid`、`PatternWaves`、`ogl`、`setEffects`、`setBackground`、`data-effects`、「动态背景」。
- 用户在真实窗口里看：设置 → 外观没有「动态背景」；设置并显示背景图片后框架和内容面板是毛玻璃、悬停辉光和圆点闪烁在；隐藏或移除图片后恢复实底。

## 回滚

改动都在代码和文档里，数据只删了两行已经不用的设置。回滚时还原这些文件、`bun add ogl@^1.0.11` 即可；旧版本读不到这两行时按默认（关闭、点阵网格）处理。
