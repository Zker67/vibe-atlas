---
name: vibe-atlas
description: 使用本机 Vibe Atlas 查询项目进度和待办、记录或整理改进点、Bug 与需求，挑选下一条工作或收尾本次会话。用户提到 Vibe Atlas，或明确要操作其中的项目记录时使用。
---

# Vibe Atlas

在项目目录运行 `vibe-atlas context --json`，从 `guide` 和 `commands` 了解当前版本的用法和权限，核对 `matchedProject` 与写入范围。若返回 `suggestedSession`，本次对话后续命令都带同一个 `--session` 值，包括收尾。

简单查询和记录可直接按返回的指南操作。离线速查用 `vibe-atlas skill`，不确定规则或参数时按需读 `vibe-atlas skill rules` 或 `vibe-atlas <命令> --help`。

同一任务沿用已选的入口。若已用 MCP 完成操作，不再通过 CLI 重复执行。结果不明的写入先查询核实。只有用户明确要求时才改进度或删除记录。

连接异常时运行 `vibe-atlas doctor`。找不到命令时，请用户在 Vibe Atlas 的「设置 → AI 接入 → CLI + Skill」检查命令路径，然后重新打开 AI 软件。
