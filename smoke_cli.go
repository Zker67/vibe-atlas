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
	run := func(input string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, setup.Program, append([]string{"--json", "--session", "smoke"}, args...)...)
		cmd.Dir = a.dataDir
		cmd.Env = append(os.Environ(), "VIBE_ATLAS_SMOKE_REPORT=", "VIBE_ATLAS_SMOKE_AI=")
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
	if data, err := run("", "skill"); err != nil || !strings.Contains(string(data), "[vibe-atlas:skill] end") {
		return fmt.Errorf("CLI guide: %v", err)
	}
	const title = "CLI 冒烟条目"
	data, err := run("", "item", "add", title, "--project", "冒烟测试项目")
	if err != nil {
		return err
	}
	var created struct{ Items []struct{ ID int64 } }
	if err := json.Unmarshal(data, &created); err != nil || len(created.Items) != 1 {
		return errors.New("CLI create did not return the item")
	}
	id := created.Items[0].ID
	const note = "分两行\n写入 **中文**"
	if _, err := run(note, "item", "note", strconv.FormatInt(id, 10), "--append", "-"); err != nil {
		return err
	}
	data, err = run("", "wrap-up")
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
	seen, err := mygo.EvalAs[bool](main.Page(), `
		const until = async (check) => {
			for (let i = 0; i < 100; i++) {
				if (check()) return true;
				await new Promise((r) => setTimeout(r, 50));
			}
			return false;
		};
		const row = () => document.querySelector('[data-item-id="`+strconv.FormatInt(id, 10)+`"]');
		if (!await until(() => row()?.querySelector('[aria-label*="通过 CLI"]'))) return false;
		document.dispatchEvent(new KeyboardEvent("keydown", { key: ",", ctrlKey: true, bubbles: true, cancelable: true }));
		const dialog = () => document.querySelector('[role="dialog"]');
		if (!await until(dialog)) return false;
		const tab = [...dialog().querySelectorAll('[role="tab"]')].find((t) => t.textContent.trim() === "AI 接入");
		tab?.focus();
		tab?.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, button: 0 }));
		const button = (label) => [...(dialog()?.querySelectorAll("button") ?? [])].find((b) => b.textContent.trim() === label);
		if (!await until(() => dialog()?.querySelector('[aria-label="复制验证命令"]') && dialog().textContent.includes("终端 · CLI"))) return false;
		button("MCP")?.click();
		if (!await until(() => dialog()?.textContent.includes("claude mcp add"))) return false;
		button("CLI + Skill")?.click();
		if (!await until(() => dialog()?.querySelector('[aria-label="复制验证命令"]'))) return false;
		document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
		return await until(() => !dialog());
	`)
	if err != nil || !seen {
		return fmt.Errorf("CLI change label or settings: %v", err)
	}
	list, err := a.atlas.AIChanges(store.AIChangeFilter{Target: "item", TargetID: id})
	if err != nil || len(list) != 2 || list[0].Session != list[1].Session {
		return errors.New("CLI calls were not grouped")
	}
	undo, err := a.atlas.UndoAISession(list[0].Session, false)
	if err != nil || len(undo.Undone) != 2 {
		return fmt.Errorf("CLI undo: %v", err)
	}
	return nil
}
