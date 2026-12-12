# 09 实施报告

状态：`[partial]`：01～05 都已实现，类型检查、lint、前端测试和打包后冒烟测试通过，等用户在真实窗口里验收

## 实际改动

| 阶段 | 文件 | 改动 |
|---|---|---|
| 01 | `src/lib/labels.ts` | 新增 `TIERS`（从 `settings-ai.tsx` 移过来）、`tierInfo`、`tierAllows`、`MCP_ABILITIES`（5 条能力，各自的最低档位，按 `internal/mcp/tier.go` 写） |
| 01 | `src/state/dialogs.ts`、`src/components/app/dialogs.tsx` | `ConfirmRequest` 加 `body?: ReactNode`；有 `body` 时确认框加宽到 `max-w-md`，显示在一句话说明下面 |
| 01 | `src/components/app/bullets.tsx`（新） | `Bullets`：一条一件事的小字列表，设置卡片和确认框共用 |
| 01 | `src/components/app/settings-ai.tsx` | 开启确认框按档位列出 ✓ / ✗ 和「你始终掌控」（只读时只一句）；权限卡片下面列当前档位能做和不能做的事（`TierAbilities`）；接入卡片改成四步（`ConnectStep`）；写入范围的长提示拆成卡片里的小字（「只限当前文件夹」时才列出怎么认项目）；三张卡片的 ⓘ 都缩成一两句 |
| 02 | `src/components/app/help-dialog.tsx`、`src/index.css` | `Feature` 加 `summary` / `rows` / `more`；`Actions` 可以嵌在卡片里（`bare`），左列可以放按键；`More`（原生 `<details>`，默认收起）；`Ui`、`Path`；`LinkGuide` 拉线示意；`StageRow` 六个阶段标签；`TierMatrix` 权限对照表。`.help-more` 的展开动画放在 `@supports (interpolate-size: allow-keywords) and selector(::details-content)` 里，不支持时直接展开，减少动态效果时不动画 |
| 03 | `src/components/app/help-dialog.tsx` | 目录 10 节：原「项目总览」（`overview`）拆成「项目与总览」（`project`）和「找东西」（`find`）；逐节按写作规范改写 |
| 04 | `src/components/app/settings-dialog.tsx` | 会话来源、粘贴和拖入的文件、回收站保留多久、自动检查更新：ⓘ 留一句，其余按当前选项在卡片里列出 |
| 04 | `src/components/app/ai-changes.tsx` | 撤回整次会话：三种撤回方式列成条；撤回冲突：冲突原因列成条，后果一句话（`reasonList`，toast 仍用原来的 `reasons` 文字） |
| 05 | `docs/product.md`、`src/README.md` | 设置、使用说明、AI 接入三处描述同步；`labels`、`dialogs`、`bullets` 的说明 |

## 事实对照

改写使用说明时逐条对照了旧文案，每条事实都在摘要、操作表或「细节」里。有两处措辞调整：

- 「只读」档原来写「……知道哪些正在进行」，合进对照表的第一行「看所有组织的项目、改进点、备注和总览」；
- 对照表比原来的三张档位卡片多写了「改类型和链接」「移到其他模块或项目」，这是按 `tier.go`（`update_item` 能改类型和链接、`move_items` 是可改内容档）补全的，原来漏了。

## 验证

- `bun run typecheck`、`bun run lint`：通过；
- `bun test tests`：78 个测试通过；
- 打包后冒烟测试：`ok: true`，没有失败的分项；`look.helpBarShown`（使用说明内容比弹窗长、滚动条可见）、`look.helpClosed`、`palette` 各项都通过；
- Go 端没有改动，没跑 `go test`。

## 偏离计划的地方

- **打包方式**：`bun run build` 编译成功，但最后一步替换 `build/windows-amd64` 失败。原因是用户正从这个文件夹运行 Vibe Atlas，不能关掉。改用 `mygo build -o <临时目录> -skip-installer` 打到临时目录，在那里跑冒烟测试，测完删掉临时目录。所以 `build/windows-amd64` 仍是旧版本。
- **04 的范围**：计划里的字数是按字节算的。按字算，`look-settings.tsx` 两处只有 44、45 字，没改；`settings-dialog.tsx` 里 40 多字的「开机自动启动」「老板键」「子改进点沿用上级的链接」也没改。
- **确认框宽度**：计划把加宽写成失败分支；实际直接在有 `body` 时加宽，因为两块列表放在 `max-w-sm` 里太挤。
- **权限清单的位置**：放在 `lib/labels.ts`，没有新建 `mcp-tiers.ts`。

## 没能自己确认、交给用户验收的

（界面视觉不截图自验，按项目约定交给用户）

1. 设置 → AI 接入：从「关闭」分别切到三个档位，看确认框；看权限卡片下面的清单、四步接入、写入范围的小字；
2. `F1` 使用说明：新目录 10 节，每节扫一遍；展开几个「细节」，看展开动画，展开后再滚动，看导览高亮对不对；
3. 从 设置 → AI 接入 底部「AI 会读到的说明」打开，应停在「AI 接入」；从 设置 → 常规「在使用说明中查看」打开，应停在「快捷键」；
4. 设置其他分页：悬停 ⓘ 只有一句；会话来源、粘贴的文件、回收站、自动检查更新，切换选项时卡片里的小字跟着变；
5. AI 改动记录：撤回整次会话的确认框。
