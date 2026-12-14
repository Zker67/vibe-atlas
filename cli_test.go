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

func TestCLINamedSessionKeepsClient(t *testing.T) {
	for _, agent := range []struct{ env, id, name string }{
		{"CODEX_THREAD_ID", "thread-a", "codex"},
		{"CLAUDE_CODE_SESSION_ID", "0b8a3e52-6f0d-4c3a-9a51-2f0c3d4e5f60", "claude"},
	} {
		t.Run(agent.name, func(t *testing.T) {
			e := newCLI(t)
			t.Setenv(agent.env, agent.id)
			e.run(0, "", "item", "add", "自动会话", "--link-session")
			e.run(0, "", "item", "add", "命名会话", "--session", "work")
			t.Setenv("VIBE_ATLAS_SESSION", "work")
			e.run(0, "", "item", "add", "环境指定")
			changes := mustDo[[]store.AIChangeEntry](t)(e.a.AIChanges(store.AIChangeFilter{}))
			if len(changes) != 3 || changes[0].Session == "" || changes[0].Session != changes[1].Session || changes[0].Session == changes[2].Session {
				t.Fatalf("incorrect grouping: %+v", changes)
			}
			for _, entry := range changes[:2] {
				if entry.Client != "vibe-atlas-cli/"+agent.name || entry.AgentSession != "" {
					t.Errorf("source = %q, link = %q", entry.Client, entry.AgentSession)
				}
			}
			if got := e.run(0, "", "wrap-up")["text"].(string); !strings.Contains(got, "命名会话") || !strings.Contains(got, "环境指定") || strings.Contains(got, "自动会话") {
				t.Fatal(got)
			}
			t.Setenv("VIBE_ATLAS_SESSION", "")
			if got := e.run(0, "", "wrap-up")["text"].(string); !strings.Contains(got, "自动会话") || strings.Contains(got, "命名会话") {
				t.Fatal(got)
			}
		})
	}
}

func TestCLIUndoTogether(t *testing.T) {
	e := newCLI(t)
	list := func(f store.AIChangeFilter) []store.AIChangeEntry {
		t.Helper()
		return mustDo[[]store.AIChangeEntry](t)(e.a.AIChanges(f))
	}
	e.run(0, "", "item", "add", "独立命令一")
	e.run(0, "", "item", "add", "独立命令二")
	two := list(store.AIChangeFilter{})
	if len(two) != 2 || two[0].CanUndoTogether || two[1].CanUndoTogether {
		t.Fatal("unrelated commands offered a session undo", two)
	}
	e.run(0, `[{"title":"批量一"},{"title":"批量二"}]`, "item", "add", "--stdin")
	batch := list(store.AIChangeFilter{Limit: 1})[0]
	if !batch.CanUndoTogether || batch.Session == "" {
		t.Fatal("one command can create multiple undoable changes", batch)
	}
	undo := mustDo[store.UndoResult](t)(e.a.UndoAISession(batch.Session, false))
	if len(undo.Undone) != 2 {
		t.Fatal(undo)
	}
	t.Setenv("VIBE_ATLAS_SESSION", "filtered")
	e.run(0, "", "item", "add", "项目一")
	e.run(0, "", "item", "add", "项目二", "--project", "另外的项目")
	latest := list(store.AIChangeFilter{Limit: 1})[0]
	filter := store.AIChangeFilter{ProjectID: latest.ProjectID}
	if got := list(filter); len(got) != 1 || !got[0].CanUndoTogether {
		t.Fatal("missing undo across filters", got)
	}
	mustDo[store.UndoResult](t)(e.a.UndoAIChange(latest.ID, false))
	for _, entry := range list(store.AIChangeFilter{}) {
		if entry.CanUndoTogether {
			t.Fatalf("duplicate undo with one change remaining: %+v", entry)
		}
	}
}

func TestCLIProjectOrganization(t *testing.T) {
	e := newCLI(t)
	work := mustDo[store.Org](t)(e.db.CreateOrg(store.OrgDraft{Name: "Work"}))
	p := mustDo[store.Project](t)
	ordinary := p(e.db.AddProject(store.ProjectDraft{Name: "零碎"}, ""))
	var chores store.Project
	for _, project := range mustDo[[]store.Project](t)(e.db.Projects()) {
		if project.OrgID == work.ID && project.Kind == store.KindChores {
			chores = p(e.db.RenameProject(project.ID, "零碎"))
		}
	}
	if chores.ID == 0 {
		t.Fatal("missing chores")
	}
	for _, org := range []string{"Work", "work", strconv.FormatInt(work.ID, 10)} {
		for _, name := range []string{"杂务", "chores", "零碎"} {
			got := e.run(0, "", "project", "show", name, "--org", org)["project"].(map[string]any)
			if got["id"] != float64(chores.ID) {
				t.Errorf("wrong project for %s in %s: %v", name, org, got)
			}
		}
	}
	e.run(0, "", "item", "add", "公司杂务", "--project", "零碎", "--org", "work")
	for _, ref := range []string{"当前项目", e.dir, strconv.FormatInt(ordinary.ID, 10)} {
		e.fail("tool_error", "item", "add", "不能改错组织", "--project", ref, "--org", "Work")
	}
	e.fail("tool_error", "item", "add", "没有该组织", "--project", "当前项目", "--org", "不存在")
	e.fail("tool_error", "item", "add", "名称有歧义", "--project", "零碎")
	e.svc.SetScope(mcp.ScopeFolder)
	e.fail(mcp.CodePermissionDenied, "item", "add", "范围外", "--project", "零碎", "--org", "Work")
	if e.records() != 1 || len(mustDo[[]store.Item](t)(e.db.Items(chores.ID))) != 1 {
		t.Fatal("unintended write or wrong target")
	}
	e.run(0, "", "projects", "--org", "Work")
	e.run(0, "", "search", "公司杂务", "--org", "Work")
}

func TestCLIRetryHints(t *testing.T) {
	e := newCLI(t)
	const title = "修复 update_item 误报"
	item := e.run(0, "", "item", "add", title)["items"].([]any)[0].(map[string]any)
	id := strconv.FormatInt(int64(item["id"].(float64)), 10)
	dup := e.run(1, "", "item", "add", title)["error"].(map[string]any)
	msg := dup["message"].(string)
	if dup["code"] != mcp.CodeDuplicate || !strings.Contains(msg, title) || !strings.Contains(msg, "vibe-atlas item note") ||
		!strings.Contains(msg, "--allow-duplicate") || strings.Contains(msg, "用 update_item") || dup["data"] == nil {
		t.Error(dup)
	}
	batch := e.run(1, `[{"title":"A"},{"title":"A"}]`, "item", "add", "--stdin")["error"].(map[string]any)
	hint := batch["message"].(string)
	if batch["code"] != mcp.CodeDuplicate || !strings.Contains(hint, "--stdin") || !strings.Contains(hint, "allowDuplicate") || strings.Contains(hint, "--allow-duplicate") {
		t.Error(batch)
	}
	for _, tc := range []struct {
		args []string
		read string
	}{
		{[]string{"item", "note", id, "--replace", "覆盖"}, "vibe-atlas item show"},
		{[]string{"project", "update", "--replace", "覆盖"}, "vibe-atlas project show"},
	} {
		for _, code := range []int{2, 1} {
			args := tc.args
			if code == 1 {
				args = append(args, "--expected-updated-at", "1")
			}
			p := e.run(code, "", args...)["error"].(map[string]any)
			msg := p["message"].(string)
			if !strings.Contains(msg, tc.read) || !strings.Contains(msg, "--expected-updated-at") || strings.Contains(msg, "get_item") || strings.Contains(msg, "get_project") {
				t.Error(p)
			}
			if code == 1 && (p["code"] != mcp.CodeVersionConflict || p["data"].(map[string]any)["updatedAt"] == nil) {
				t.Error(p)
			}
		}
	}
	e.fails("create_items", map[string]any{"project": "当前项目", "items": []map[string]any{{"title": title}}}, "allowDuplicate")
	if e.records() != 1 {
		t.Fatal("a refused write modified records")
	}
}

func TestCLIContextQuickGuide(t *testing.T) {
	e := newCLI(t)
	for _, tier := range []mcp.Tier{mcp.TierRead, mcp.TierEdit, mcp.TierFull} {
		e.svc.SetTier(tier)
		ctx := e.run(0, "", "context")
		guide := ctx["guide"].(string)
		if !strings.Contains(guide, "vibe-atlas search") || !strings.Contains(guide, "--session") ||
			strings.Contains(guide, "vibe-atlas item add") != tier.Allows(mcp.TierEdit) ||
			strings.Contains(guide, "vibe-atlas item status") != tier.Allows(mcp.TierFull) {
			t.Fatalf("wrong guide for %s: %s", tier, guide)
		}
		for _, name := range ctx["commands"].([]any) {
			if name == "guide" {
				t.Error("raw MCP guide in CLI recommendations")
			}
		}
	}
	e.host.Stop()
	out := e.run(0, "", "skill")["text"].(string)
	if !strings.Contains(out, "vibe-atlas item add") || !strings.Contains(out, "--append") || !strings.Contains(out, "--expected-updated-at") || strings.Count(out, "\n") > 35 {
		t.Fatal(out)
	}
}

func TestCLIRecurringItems(t *testing.T) {
	e := newCLI(t)
	added := e.run(0, "", "item", "add", "看周报", "--status", "scheduled", "--scheduled-at", "2099-01-05 09:00", "--repeat", "weekly:1,4")
	item := added["items"].([]any)[0].(map[string]any)
	if !strings.HasPrefix(item["repeat"].(string), "FREQ=WEEKLY;BYDAY=MO,TH;") || item["repeatLabel"] != "每周一、周四 09:00" {
		t.Fatal(item)
	}
	ref := strconv.FormatInt(int64(item["id"].(float64)), 10)
	// 2099-01-05 is a Monday: done, the round of Thursday comes next.
	done := e.run(0, "", "item", "status", ref, "done")
	if rounds, _ := done["rounds"].([]any); len(rounds) != 1 || !strings.Contains(rounds[0].(string), "下次 2099-01-08 09:00") {
		t.Fatal(done)
	}
	got := e.run(0, "", "item", "show", ref)
	if got["rounds"].(map[string]any)["total"] != float64(1) {
		t.Fatal(got)
	}
	e.run(0, "", "item", "status", ref, "scheduled", "--scheduled-at", "2099-01-05 09:00", "--repeat", "off")
	if it := e.run(0, "", "item", "show", ref)["item"].(map[string]any); it["repeat"] != nil {
		t.Fatal(it)
	}
	every := e.run(0, "", "item", "status", ref, "scheduled", "--scheduled-at", "2099-01-05 09:00", "--repeat", "every:3h:09:00-18:00 until:2099-02-01")
	if got := every["items"].([]any)[0].(map[string]any)["repeatLabel"]; got != "每 3 小时，09:00–18:00 之间，到 2099年2月1日" {
		t.Fatal(got)
	}
	out := e.run(1, "", "item", "status", ref, "scheduled", "--scheduled-at", "2099-01-05 09:00", "--repeat", "yearly")
	if p, _ := out["error"].(map[string]any); !strings.Contains(p["message"].(string), "循环的写法不对") {
		t.Fatal(out)
	}
}
