# src/components/wallpaper

主窗口背后的背景图片（设置 → 外观），默认没有。

| 文件 | 内容 |
|---|---|
| `wallpaper-layer.tsx` | 固定在最底层，画用户的背景图片（`settings.wallpaper`，按设置模糊、调不透明度、缩放和定位）；图片隐藏或移除时什么都不画 |

- 只有主窗口在显示背景图片时，才用 `React.lazy` 加载本目录，没有图片时这些代码不进页面。快速记录小窗永远不加载。
- 框架和内容面板的毛玻璃、条目悬停辉光、进行中圆点闪烁是 CSS，写在 `src/index.css`，只在 `html[data-wallpaper]` 下生效。`main-app.tsx` 按 `src/lib/look.ts` 的 `wallpaperShown` 切换这个属性，并把毛玻璃设置写成 `--glass-blur`、`--glass-panel`、`--glass-frame` 变量。
- 背景图片由 Go 的 `wallpaper` 协议提供（`look.go`），地址用 `settings.wallpaper.url`，不要在页面里自己拼。
