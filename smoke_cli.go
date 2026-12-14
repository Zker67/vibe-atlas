package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/egoist/mygo"

	"github.com/Zker67/vibe-atlas/internal/store"
)

// Exercise the actual console launcher, pipes and packaged resources.
// No Skill installation or PATH changes are needed to run this check.
func (a *app) smokeCLI(ctx context.Context, main *mygo.Window) error {
	setup, err := a.atlas.CLISetup()
	if err != nil {
		return err
	}
	if !setup.Available {
		return errors.New("packaged CLI missing")
	}
	const threadID = "smoke-thread"
	run := func(thread, input string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, setup.Program, append([]string{"--json", "--session", "smoke"}, args...)...)
		cmd.Dir = a.dataDir
		cmd.Env = append(os.Environ(), "VIBE_ATLAS_SMOKE_REPORT=", "VIBE_ATLAS_SMOKE_AI=",
			"CLAUDE_CODE_SESSION_ID=", "CODEX_THREAD_ID="+thread)
		cmd.Stdin = strings.NewReader(input)
		hideConsole(cmd)
		data, err := cmd.CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("CLI %s: %w (%s)", args[0], err, data)
		}
		if !json.Valid(data) {
			return nil, fmt.Errorf("CLI %s: expected JSON, got %q", args[0], data)
		}
		return data, nil
	}
	if data, err := run(threadID, "", "skill"); err != nil || !strings.Contains(string(data), "[vibe-atlas:skill] end") {
		return fmt.Errorf("CLI guide: %v", err)
	}
	const title = "CLI 冒烟条目"
	data, err := run(threadID, "", "item", "add", title, "--project", "冒烟测试项目")
	if err != nil {
		return err
	}
	var created struct{ Items []struct{ ID int64 } }
	if err := json.Unmarshal(data, &created); err != nil || len(created.Items) != 1 {
		return errors.New("CLI create did not return the item")
	}
	id := created.Items[0].ID
	const note = "分两行\n写入 **中文**"
	// One shell invocation lacks the conversation ID. The named group must
	// still include both commands while retaining each command's source.
	if _, err := run("", note, "item", "note", strconv.FormatInt(id, 10), "--append", "-"); err != nil {
		return err
	}
	data, err = run(threadID, "", "wrap-up")
	if err != nil || !strings.Contains(string(data), "新建「"+title+"」") {
		return fmt.Errorf("CLI wrap-up: %v", err)
	}
	db, err := a.atlas.store()
	if err != nil {
		return err
	}
	item, err := db.Item(id)
	if err != nil || item.Note != note {
		return errors.New("CLI stdin did not reach the item")
	}
	failed, err := mygo.EvalAs[string](main.Page(), `
		const until = async (check) => {
			for (let i = 0; i < 100; i++) {
				if (check()) return true;
				await new Promise((r) => setTimeout(r, 50));
			}
			return false;
		};
		const row = () => document.querySelector('[data-item-id="`+strconv.FormatInt(id, 10)+`"]');
		if (!await until(() => row()?.querySelector('[aria-label*="终端 通过 CLI 修改"]'))) return "CLI mark";
		document.dispatchEvent(new KeyboardEvent("keydown", { key: ",", ctrlKey: true, bubbles: true, cancelable: true }));
		const dialog = () => document.querySelector('[role="dialog"]');
		if (!await until(dialog)) return "settings";
		const tab = [...dialog().querySelectorAll('[role="tab"]')].find((t) => t.textContent.trim() === "AI 接入");
		tab?.focus();
		tab?.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, button: 0 }));
		const button = (label) => [...(dialog()?.querySelectorAll("button") ?? [])].find((b) => b.textContent.trim() === label);
		if (!await until(() => dialog()?.querySelector('[aria-label="复制验证命令"]') && dialog().textContent.includes("Codex / 通用"))) return "Skill setup";
		if (!await until(() => dialog()?.textContent.includes("Codex · CLI"))) return "last caller";
		button("MCP")?.click();
		if (!await until(() => dialog()?.textContent.includes("claude mcp add"))) return "MCP setup";
		button("CLI + Skill")?.click();
		if (!await until(() => dialog()?.querySelector('[aria-label="复制验证命令"]'))) return "CLI setup";
		button("改动记录")?.click();
		const group = (label) => [...document.querySelectorAll('[aria-label="AI 改动"] section')].find(s => s.textContent.includes(label));
		if (!await until(() => group("Codex · CLI") && group("smoke-test · MCP"))) return "change groups";
		if (group("Codex · CLI") !== group("终端 · CLI")) return "split named session";
		// Two CLI changes, but only one pending MCP change after the undo.
		if (!group("Codex · CLI").textContent.includes("撤回这次会话")) return "missing grouped undo";
		if (group("smoke-test · MCP").textContent.includes("撤回这次会话")) return "redundant single undo";
		const changes = group("Codex · CLI").closest('[role="dialog"]');
		[...changes.querySelectorAll("button")].find(b => b.textContent.trim() === "关闭")?.click();
		if (!await until(() => !changes.isConnected)) return "close changes";
		document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
		return await until(() => !dialog()) ? "" : "close settings";
	`)
	if err != nil {
		return fmt.Errorf("CLI change label or settings: %w", err)
	}
	if failed != "" {
		return fmt.Errorf("CLI check failed: %s", failed)
	}
	list, err := a.atlas.AIChanges(store.AIChangeFilter{Target: "item", TargetID: id})
	if err != nil || len(list) != 2 || list[0].Session != list[1].Session || list[1].AgentSession != "" ||
		list[1].Client != "vibe-atlas-cli/codex" || list[0].Client != "vibe-atlas-cli/terminal" {
		return errors.New("CLI calls were not grouped")
	}
	undo, err := a.atlas.UndoAISession(list[0].Session, false)
	if err != nil || len(undo.Undone) != 2 {
		return fmt.Errorf("CLI undo: %v", err)
	}
	return nil
}
