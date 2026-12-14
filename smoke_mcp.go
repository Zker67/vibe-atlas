package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/mcp"
)

// mcpChecks are the checks of smokeMCP, each true when it passed.
var mcpChecks = []string{"served", "bridged", "guided", "context", "created", "shown", "marked", "started", "editingRefused",
	"prompted", "logged", "undone", "atomic", "deduped", "reconnected", "cli", "off"}

// smokeMCP turns AI access on from the page, then connects as an AI app
// would: the built program started with the argument mcp, on stdio. It
// reads the context, records an item into the open project, which the
// queue shows with the mark of an AI change, starts it, is refused the
// notes the user writes in, gets the wrap_up prompt with what it did, sees
// its changes in 改动记录 and the start undone from there. A change whose
// second part fails leaves nothing; the same item recorded again is
// refused; a conversation with a session goes on after the page turns MCP
// off and on again. Last, it finds MCP gone once the page turns it off.
func (a *app) smokeMCP(main *mygo.Window) (map[string]any, error) {
	out := map[string]any{}
	fail := func(check string) (map[string]any, error) {
		return out, errors.New("mcp: " + check + " failed: " + jsonString(out))
	}
	tier, err := mygo.EvalAs[string](main.Page(), `return (await mygo.call("Atlas.SetMCPTier", "full")).mcpTier;`)
	if err != nil {
		return out, err
	}
	var info mcp.Info
	for i := 0; i < 50; i++ {
		if info, err = mcp.ReadInfo(a.dataDir); err == nil && info.Enabled && info.Port != 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	out["served"] = tier == "full" && info.Enabled && info.Port != 0
	if out["served"] != true {
		return fail("served")
	}

	exe, err := os.Executable()
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "smoke-test", Version: "1"}, nil).
		Connect(ctx, &sdk.CommandTransport{Command: exec.Command(exe, "mcp")}, nil)
	out["bridged"] = err == nil
	if err != nil {
		out["bridgeError"] = err.Error()
		return fail("bridged")
	}
	defer cs.Close()
	out["guided"] = strings.Contains(cs.InitializeResult().Instructions, "进度由用户掌控")

	call := func(name string, args map[string]any) (map[string]any, string) {
		res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			return nil, err.Error()
		}
		if res.IsError {
			var texts []string
			for _, c := range res.Content {
				if t, ok := c.(*sdk.TextContent); ok {
					texts = append(texts, t.Text)
				}
			}
			return nil, strings.Join(texts, "\n")
		}
		var v map[string]any
		b, _ := json.Marshal(res.StructuredContent)
		_ = json.Unmarshal(b, &v)
		return v, ""
	}
	got, msg := call("get_context", nil)
	open, _ := got["openProject"].(map[string]any)
	out["context"] = msg == "" && got["tier"] == "full" && open["name"] == "冒烟测试项目"
	if out["context"] != true {
		out["contextError"] = msg
		return fail("context")
	}

	const title = "MCP 记下的冒烟条目"
	got, msg = call("create_items", map[string]any{"project": "冒烟测试项目", "items": []map[string]any{{"title": title, "type": "bug"}}})
	items, _ := got["items"].([]any)
	var id float64
	if len(items) == 1 {
		id, _ = items[0].(map[string]any)["id"].(float64)
	}
	out["created"] = msg == "" && id > 0
	if out["created"] != true {
		out["createError"] = msg
		return fail("created")
	}

	shown, err := mygo.EvalAs[map[string]any](main.Page(), `
		const until = async (check, ms = 5000) => {
			for (let t = 0; t < ms; t += 50) {
				const v = check();
				if (v) return v;
				await new Promise((r) => setTimeout(r, 50));
			}
			return null;
		};
		const row = await until(() => [...document.querySelectorAll("[data-item-id]")].find((r) => r.textContent.includes(`+jsonString(title)+`)));
		const mark = row && await until(() => row.querySelector('[aria-label*="通过 MCP"]'));
		return { shown: !!row, marked: !!mark, label: mark ? mark.getAttribute("aria-label") : "" };
	`)
	if err != nil {
		return out, err
	}
	out["shown"], out["marked"], out["markLabel"] = shown["shown"], shown["marked"], shown["label"]

	got, msg = call("set_item_status", map[string]any{"ids": []float64{id}, "status": "doing"})
	started, _ := got["items"].([]any)
	out["started"] = msg == "" && len(started) == 1 && started[0].(map[string]any)["status"] == "doing"

	// The user writes in the notes: the AI may not change them.
	if _, err := mygo.EvalAs[any](main.Page(), `await mygo.call("Atlas.SetEditing", "note", `+jsonString(id)+`, true); return null;`); err != nil {
		return out, err
	}
	_, msg = call("update_item", map[string]any{"id": id, "note": "AI 想插一句"})
	out["editingRefused"] = strings.Contains(msg, mcp.CodeUserEditing)
	if _, err := mygo.EvalAs[any](main.Page(), `await mygo.call("Atlas.SetEditing", "note", `+jsonString(id)+`, false); return null;`); err != nil {
		return out, err
	}

	// The prompts, through the bridge: wrap_up lists what this connection did.
	prompts, err := cs.ListPrompts(ctx, nil)
	wrap, err2 := cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: "wrap_up"})
	if err == nil && err2 == nil && len(prompts.Prompts) == 2 && len(wrap.Messages) == 1 {
		text, _ := wrap.Messages[0].Content.(*sdk.TextContent)
		out["prompted"] = text != nil && strings.Contains(text.Text, "开始「"+title+"」")
	}

	// 改动记录 lists both changes; undoing the start leaves the item as it
	// was made, which the queue shows.
	logged, err := mygo.EvalAs[map[string]any](main.Page(), `
		const until = async (check, ms = 5000) => {
			for (let t = 0; t < ms; t += 50) {
				const v = check();
				if (v) return v;
				await new Promise((r) => setTimeout(r, 50));
			}
			return null;
		};
		const list = await mygo.call("Atlas.AIChanges", { projectId: 0, session: "", target: "item", targetId: `+jsonString(id)+`, limit: 0 });
		const res = await mygo.call("Atlas.UndoAIChange", list[0].id, false);
		const row = () => [...document.querySelectorAll("[data-item-id]")].find((r) => r.textContent.includes(`+jsonString(title)+`));
		const mark = await until(() => row()?.querySelector('[aria-label*="通过 MCP 新建"]'));
		return { texts: list.map((e) => e.text), undone: res.undone.length, conflicts: res.conflicts.length, mark: mark ? mark.getAttribute("aria-label") : "" };
	`)
	if err != nil {
		return out, err
	}
	texts, _ := logged["texts"].([]any)
	out["logged"] = len(texts) == 2 && texts[0] == "开始「"+title+"」" && texts[1] == "新建「"+title+"」"
	out["undone"] = logged["undone"] == float64(1) && logged["conflicts"] == float64(0) && logged["mark"] != ""
	out["undoMark"] = logged["mark"]

	// The notes go in, then the module fails: neither stays, nor a record.
	db, err := a.atlas.store()
	if err != nil {
		return out, err
	}
	_, msg = call("update_item", map[string]any{"id": id, "note": "AI 补充", "module": "不存在的模块"})
	after, err := db.Item(int64(id))
	out["atomic"] = msg != "" && err == nil && after.Note == "" && after.AIChange != nil && after.AIChange.Action == "create_items"

	// Recorded again, as after a lost answer: refused, still one.
	_, msg = call("create_items", map[string]any{"project": "冒烟测试项目", "items": []map[string]any{{"title": title, "type": "bug"}}})
	same := 0
	if all, err := db.AllItems(); err == nil {
		for _, x := range all {
			if x.Title == title {
				same++
			}
		}
	}
	out["deduped"] = strings.Contains(msg, mcp.CodeDuplicate) && same == 1

	// A conversation that speaks the protocol with sessions, through its
	// own bridge: MCP off and on again in between, the next call gets
	// through.
	legacy, err := sdk.NewClient(&sdk.Implementation{Name: "smoke-test-legacy", Version: "1"}, nil).
		Connect(ctx, &sdk.CommandTransport{Command: exec.Command(exe, "mcp")}, &sdk.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if err != nil {
		out["legacyError"] = err.Error()
		return fail("reconnected")
	}
	defer legacy.Close()
	first, firstErr := legacy.CallTool(ctx, &sdk.CallToolParams{Name: "get_context"})
	if _, err := mygo.EvalAs[any](main.Page(), `
		await mygo.call("Atlas.SetMCPTier", "off");
		return (await mygo.call("Atlas.SetMCPTier", "full")).mcpTier;
	`); err != nil {
		return out, err
	}
	again, againErr := legacy.CallTool(ctx, &sdk.CallToolParams{Name: "get_context"})
	out["reconnected"] = firstErr == nil && !first.IsError && againErr == nil && !again.IsError
	if againErr != nil {
		out["reconnectError"] = againErr.Error()
	}
	if err := a.smokeCLI(ctx, main); err != nil {
		return out, err
	}
	out["cli"] = true
	// Where it serves now, to find it closed once turned off.
	if info, err = mcp.ReadInfo(a.dataDir); err != nil {
		return out, err
	}
	port := info.Port

	if _, err := mygo.EvalAs[any](main.Page(), `
		await mygo.call("Atlas.DeleteItem", `+jsonString(id)+`);
		return (await mygo.call("Atlas.SetMCPTier", "off")).mcpTier;
	`); err != nil {
		return out, err
	}
	for i := 0; i < 50; i++ {
		if info, err = mcp.ReadInfo(a.dataDir); err == nil && !info.Enabled {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	conn, dialErr := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
	if conn != nil {
		conn.Close()
	}
	out["off"] = !info.Enabled && info.Port == 0 && dialErr != nil
	for _, k := range mcpChecks {
		if out[k] != true {
			return fail(k)
		}
	}
	return out, nil
}
