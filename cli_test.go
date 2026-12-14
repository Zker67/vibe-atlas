package main

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/Zker67/vibe-atlas/internal/cli"
	"github.com/Zker67/vibe-atlas/internal/mcp"
	"github.com/Zker67/vibe-atlas/internal/store"
)

type cliEnv struct {
	*mcpEnv
	host *mcp.Host
}

func newCLI(t *testing.T) cliEnv {
	t.Helper()
	e := newMCPEnv(t, mcp.TierFull)
	t.Chdir(e.dir)
	for _, key := range []string{"CODEX_THREAD_ID", "CLAUDE_CODE_SESSION_ID", "VIBE_ATLAS_SESSION"} {
		t.Setenv(key, "")
	}
	add := mustDo[store.Project](t)
	add(e.db.AddProject(store.ProjectDraft{Name: "当前项目", FolderPath: e.dir}, ""))
	add(e.db.AddProject(store.ProjectDraft{Name: "另外的项目"}, ""))
	return cliEnv{e, startHost(t, e, 0)}
}

// Each run creates its own short-lived client, like two shell commands.
func (e cliEnv) run(want int, input string, args ...string) map[string]any {
	e.t.Helper()
	var out, stderr bytes.Buffer
	app := cli.App{Version: "test", DataDir: e.dir}
	code := app.Run(append(args, "--json"), strings.NewReader(input), &out, &stderr)
	var obj map[string]any
	if err := json.Unmarshal(out.Bytes(), &obj); err != nil || code != want || stderr.Len() != 0 {
		e.t.Fatalf("%v: exit %d, want %d, stdout %s, stderr %s, JSON error %v", args, code, want, out.String(), stderr.String(), err)
	}
	return obj
}

func (e cliEnv) fail(code string, args ...string) {
	e.t.Helper()
	out := e.run(1, "", args...)
	p, _ := out["error"].(map[string]any)
	if p["code"] != code {
		e.t.Fatalf("%v: want %s, got %v", args, code, out)
	}
}

func TestCLIConversation(t *testing.T) {
	e := newCLI(t)
	t.Setenv("CODEX_THREAD_ID", "first-thread")
	e.run(0, "", "doctor")
	ctx := e.run(0, "", "context")
	if ctx["matchedProject"].(map[string]any)["name"] != "当前项目" || ctx["suggestedSession"] != nil {
		t.Fatal(ctx)
	}
	got := e.run(0, "", "item", "add", "本次对话", "--link-session", "--type", "bug")
	item := got["items"].([]any)[0].(map[string]any)
	id := int64(item["id"].(float64))
	ref := strconv.FormatInt(id, 10)
	if item["deeplink"] != "codex://threads/first-thread" {
		t.Fatal(item)
	}
	e.run(0, "第一段\n\n第二段", "item", "note", ref, "--append", "-")
	e.run(0, "", "item", "status", ref, "doing")
	var detail struct{ Note string }
	e.ok("get_item", map[string]any{"id": id}, &detail)
	if detail.Note != "第一段\n\n第二段" {
		t.Fatal(detail)
	}
	if !strings.Contains(e.run(0, "", "wrap-up")["text"].(string), "新建「本次对话」") {
		t.Fatal("missing CLI changes")
	}
	if e.run(0, "", "context")["doing"].([]any)[0].(map[string]any)["mine"] != true {
		t.Fatal("missing mine")
	}
	if got := e.svc.LastCall(); got.Name != "vibe-atlas-cli/codex" || got.Since == 0 {
		t.Fatal(got)
	}
	t.Setenv("CODEX_THREAD_ID", "second-thread")
	e.run(0, "", "item", "add", "另一条")
	if strings.Contains(e.run(0, "", "wrap-up")["text"].(string), "新建「本次对话」") {
		t.Fatal("mixed two sessions")
	}
	entries := mustDo[[]store.AIChangeEntry](t)(e.db.AIChanges(store.AIChangeFilter{}))
	if len(entries) != 4 || entries[0].Session == entries[1].Session || entries[1].Session != entries[3].Session {
		t.Fatal(entries)
	}
	res := mustDo[store.UndoResult](t)(e.a.UndoAISession(entries[1].Session, false))
	if len(res.Undone) != 3 || len(res.Conflicts) != 0 {
		t.Fatal(res)
	}
	if got := e.run(0, "", "items")["items"].([]any); len(got) != 1 || got[0].(map[string]any)["title"] != "另一条" {
		t.Fatal(got)
	}
}

func TestCLINamedSessionAndPermissions(t *testing.T) {
	e := newCLI(t)
	session := e.run(0, "", "context")["suggestedSession"].(string)
	if session == "" {
		t.Fatal("no suggested session")
	}
	e.fail("session_required", "wrap-up")
	t.Setenv("VIBE_ATLAS_SESSION", session)
	e.svc.SetScope(mcp.ScopeFolder)
	e.fail(mcp.CodePermissionDenied, "item", "add", "错项目", "--project", "另外的项目")
	e.svc.SetTier(mcp.TierRead)
	if got := e.run(0, "", "context"); strings.Contains(jsonString(got["commands"]), "item add") || !strings.Contains(jsonString(got["commands"]), "item show") {
		t.Fatalf("unexpected read-only catalog: %v", got)
	}
	e.fail(mcp.CodePermissionDenied, "item", "add", "不允许")
	e.svc.SetTier(mcp.TierEdit)
	got := e.run(0, "", "item", "add", "补全测试")
	it := got["items"].([]any)[0].(map[string]any)
	id := int64(it["id"].(float64))
	ref := strconv.FormatInt(id, 10)
	e.fail(mcp.CodeDuplicate, "item", "add", "补全测试")
	e.fail(mcp.CodePermissionDenied, "item", "status", ref, "done")
	e.fail(mcp.CodeVersionConflict, "item", "note", ref, "--replace", "bad", "--expected-updated-at", "1")
	e.a.SetEditing("note", id, true)
	e.fail(mcp.CodeUserEditing, "item", "note", ref, "--append", "bad")
	e.a.SetEditing("note", id, false)
	if e.records() != 1 {
		t.Fatal("refused writes changed data")
	}
	e.svc.SetTier(mcp.TierFull)
	away := mustDo[store.Project](t)(e.db.AddProject(store.ProjectDraft{Name: "别处"}, ""))
	foreign := mustDo[store.Item](t)(e.db.CreateItem(store.NewItem{ProjectID: away.ID, Title: "不要改"}))
	e.fail(mcp.CodePermissionDenied, "item", "status", strconv.FormatInt(foreign.ID, 10), "done")
	e.run(0, "", "item", "update", ref, "--title", "已改名")
	if text := e.run(0, "", "wrap-up")["text"].(string); !strings.Contains(text, "补全测试") || !strings.Contains(text, "已改名") {
		t.Fatal(text)
	}
	if text := e.run(0, "", "wrap-up", "--session", "fresh")["text"].(string); strings.Contains(text, "补全测试") {
		t.Fatal(text)
	}
	if out := e.run(3, "", "item", "status", ref+",999999", "doing"); len(out["failed"].([]any)) != 1 || len(out["items"].([]any)) != 1 {
		t.Fatal(out)
	}
	e.host.Stop()
	e.fail("disabled", "context")
	e.run(0, "", "skill", "rules")
}

func TestCLICommands(t *testing.T) {
	e := newCLI(t)
	e.run(0, "", "guide", "concepts")
	e.run(0, "", "projects", "--include-finished")
	e.run(0, "", "module", "add", "界面")
	e.run(0, "说明", "project", "update", "--stage", "testing", "--append", "-")
	if p := e.run(0, "", "project", "show"); p["description"] != "说明" {
		t.Fatal(p)
	}
	batch := e.run(0, `[{"title":"项目设置","module":"界面"},{"title":"提交反馈","type":"feature"}]`, "item", "add", "--stdin")
	items := batch["items"].([]any)
	ref := func(i int) string {
		return strconv.FormatInt(int64(items[i].(map[string]any)["id"].(float64)), 10)
	}
	a, b := ref(0), ref(1)
	e.run(0, "", "item", "link", a, b)
	e.run(0, "", "item", "show", b)
	if got := e.run(0, "", "next")["text"].(string); !strings.Contains(got, "项目设置") || strings.Contains(got, "提交反馈") || !strings.Contains(got, "vibe-atlas item status") || strings.Contains(got, "--link-session") {
		t.Fatal(got)
	}
	e.run(0, "", "item", "link", a, b, "--remove")
	e.run(0, "", "item", "move", b, "--anchor", a, "--place", "inside")
	if hits := e.run(0, "", "search", "提交")["hits"].([]any); len(hits) != 1 {
		t.Fatal(hits)
	}
	e.run(0, "", "item", "trash", a)
	e.run(0, "", "item", "move", b, "--project", "另外的项目")
	if got := e.run(0, "", "items", "--status", "todo,doing", "--project", "另外的项目"); got["total"] != float64(1) {
		t.Fatal(got)
	}
}
