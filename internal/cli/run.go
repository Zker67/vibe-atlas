package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/mcp"
)

// App is the local desktop installation the command belongs to.
type App struct {
	Version string
	Program string
	DataDir string
}

type problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Run writes one result. Exit 2 is a usage error, 1 a failed operation,
// 3 a batch of status changes with both successes and failures.
func (app App) Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	in, err := parse(args, stdin)
	asJSON := in.json
	if err != nil {
		if i := slices.Index(args, "--"); i >= 0 {
			args = args[:i]
		}
		asJSON = asJSON || slices.Contains(args, "--json")
	}
	fail := func(p *problem) int {
		if asJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]any{"error": p})
		} else {
			fmt.Fprintf(stderr, "%s: %s\n", p.Code, p.Message)
		}
		if p.Code == "usage" {
			return 2
		}
		return 1
	}
	if err != nil {
		return fail(&problem{Code: "usage", Message: err.Error()})
	}

	var result map[string]any
	var text string
	switch {
	case in.showHelp:
		text, err = help(in.topic)
	case in.cmd.name == "version":
		text = "Vibe Atlas " + app.Version
		result = map[string]any{"version": app.Version}
	case in.cmd.name == "skill":
		text, err = skill(app.Version, in.topic)
	default:
		var p *problem
		result, p = app.call(in)
		if p != nil {
			return fail(p)
		}
	}
	if err != nil {
		return fail(&problem{Code: "usage", Message: err.Error()})
	}
	if result == nil {
		result = map[string]any{"text": text}
	}
	if !asJSON && text == "" {
		text = summary(in.cmd.method, result)
	}
	if !asJSON && text != "" {
		_, err = fmt.Fprintln(stdout, strings.TrimRight(text, "\n"))
	} else {
		encoder := json.NewEncoder(stdout)
		encoder.SetEscapeHTML(false)
		if !asJSON {
			encoder.SetIndent("", "  ")
		}
		err = encoder.Encode(result)
	}
	if err != nil {
		fmt.Fprintln(stderr, "没能输出结果，请在重试写入前核实改动。", err)
		return 1
	}
	if failures, ok := result["failed"].([]any); ok && len(failures) != 0 {
		return 3
	}
	return 0
}

func (app App) call(in invocation) (map[string]any, *problem) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	headers, clientName := mcp.CLIHeaders(in.session)
	identified := headers.Get(mcp.HeaderBridge) != ""
	if in.cmd.name == "wrap-up" && !identified {
		return nil, &problem{Code: "session_required", Message: "无法识别本次对话。请使用本次操作时的 --session 名称。未分组的改动可在「AI 改动记录」查看。"}
	}

	bridge := mcp.Bridge{DataDir: app.DataDir, Exe: app.Program, Headers: headers}
	doctor := in.cmd.name == "doctor"
	cs, err := bridge.ConnectCLI(ctx, app.Version, clientName, !doctor)
	if err != nil {
		if errors.Is(err, mcp.ErrDisabled) {
			return nil, &problem{Code: "disabled", Message: err.Error()}
		}
		msg := err.Error() + "。请检查 Vibe Atlas 的「设置 → AI 接入」。"
		if doctor {
			msg += "诊断不会启动程序，运行 vibe-atlas context 可按需启动。"
		}
		return nil, &problem{Code: "unavailable", Message: msg}
	}
	defer cs.Close()
	if in.cmd.name == "next" || in.cmd.name == "wrap-up" {
		return prompt(ctx, cs, in)
	}
	method := in.cmd.method
	if doctor {
		method = "get_context"
	}
	res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: method, Arguments: in.params})
	if err != nil {
		// A tier change removes unavailable tools from the MCP catalog.
		if strings.Contains(err.Error(), "unknown tool") {
			return nil, &problem{Code: mcp.CodePermissionDenied, Message: "当前服务未开放这个操作，请检查「设置 → AI 接入」的权限和程序版本。"}
		}
		if slices.Contains(mcp.ToolsOf(mcp.TierRead), method) {
			return nil, &problem{Code: "unavailable", Message: err.Error()}
		}
		return nil, &problem{Code: "unknown_result", Message: "未收到完整的写入结果，操作可能已经生效。请先查询核实，不要直接重试。"}
	}
	if res.IsError {
		if fields, ok := res.Meta[mcp.ErrorMeta].(map[string]any); ok {
			code, _ := fields["code"].(string)
			message, _ := fields["message"].(string)
			if code != "" && message != "" {
				return nil, &problem{Code: code, Message: in.retryHint(code, message), Data: fields["data"]}
			}
		}
		var messages []string
		for _, content := range res.Content {
			if t, ok := content.(*sdk.TextContent); ok {
				messages = append(messages, t.Text)
			}
		}
		return nil, &problem{Code: "tool_error", Message: strings.Join(messages, "\n")}
	}
	out, ok := res.StructuredContent.(map[string]any)
	if !ok {
		return nil, &problem{Code: "invalid_result", Message: "服务没有返回预期的对象，请先核实写入结果。"}
	}
	if doctor {
		return map[string]any{
			"ok": true, "version": app.Version, "tier": out["tier"], "scope": out["scope"],
			"sessionDetected": identified, "serverVersion": cs.InitializeResult().ServerInfo.Version,
		}, nil
	}
	if method == "get_context" {
		allowed := make(map[string]bool)
		tools, _ := out["tools"].([]any)
		for _, method := range tools {
			if name, ok := method.(string); ok {
				allowed[name] = true
			}
		}
		var names []string
		for _, c := range commands {
			if c.method != "get_guide" && (allowed[c.method] || c.method == "start_next" || c.method == "wrap_up") {
				names = append(names, c.name)
			}
		}
		delete(out, "tools")
		out["guide"] = quickGuide(allowed["create_items"], allowed["set_item_status"])
		out["commands"] = names
		if !identified {
			// A fresh suggestion, never a directory-wide implicit session.
			var id [12]byte
			_, _ = rand.Read(id[:])
			out["suggestedSession"] = hex.EncodeToString(id[:])
		}
	}
	return out, nil
}

// Add CLI-specific recovery steps without substituting text inside titles,
// notes or the structured details. Batch input uses JSON fields, not flags.
func (in invocation) retryHint(code, message string) string {
	switch code {
	case mcp.CodeDuplicate:
		if _, batch := in.params["items"].([]map[string]json.RawMessage); batch {
			return message + "请合并重复项或修改标题。确需重名时，在 --stdin 数组的对应条目中设置 allowDuplicate 为 true。"
		}
		return message + "要补充已有条目，用 vibe-atlas item note ID --append \"内容\"。确实是另一件事时，改标题或加 --allow-duplicate。"
	case mcp.CodeVersionConflict:
		return fmt.Sprintf("读取后内容已改变。请用 %s 重读并合并修改，再把新的 updatedAt 传给 --expected-updated-at。", in.cmd.readCommand())
	}
	return message
}

func prompt(ctx context.Context, cs *sdk.ClientSession, in invocation) (map[string]any, *problem) {
	args := map[string]string{}
	if project, ok := in.params["project"].(string); ok {
		args["project"] = project
	}
	res, err := cs.GetPrompt(ctx, &sdk.GetPromptParams{Name: in.cmd.method, Arguments: args})
	if err != nil {
		return nil, &problem{Code: "prompt_error", Message: err.Error()}
	}
	var parts []string
	for _, message := range res.Messages {
		if t, ok := message.Content.(*sdk.TextContent); ok {
			parts = append(parts, t.Text)
		}
	}
	return map[string]any{"text": strings.Join(parts, "\n")}, nil
}
