package main

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/mcp"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// agentHeaders are the headers of a bridge started by an AI app in cwd,
// in the conversation session (a Claude Code session id), either "" for
// none.
func agentHeaders(cwd, session string) http.Header {
	h := http.Header{}
	if cwd != "" {
		h.Set(mcp.HeaderCwd, url.PathEscape(cwd))
	}
	if session != "" {
		h.Set(mcp.HeaderAgentSession, "claude-session:"+session)
	}
	return h
}

// With the scope folder, a conversation changes only the project of the
// folder its bridge was started in, and the chores of its organization.
func TestMCPScope(t *testing.T) {
	e := newMCPEnv(t, mcp.TierFull)
	p := mustDo[store.Project](t)
	it := mustDo[store.Item](t)
	home := p(e.db.AddProject(store.ProjectDraft{Name: "规则恐怖", FolderPath: filepath.Join(e.dir, "game")}, ""))
	away := p(e.db.AddProject(store.ProjectDraft{Name: "关卡工具", FolderPath: filepath.Join(e.dir, "tools")}, ""))
	work := mustDo[store.Org](t)(e.db.CreateOrg(store.OrgDraft{Name: "IndieArk"}))
	p(e.db.AddProject(store.ProjectDraft{Name: "官网", OrgID: work.ID}, ""))
	mine := it(e.db.CreateItem(store.NewItem{ProjectID: home.ID, Title: "本项目的"}))
	x := it(e.db.CreateItem(store.NewItem{ProjectID: away.ID, Title: "别的项目的 1"}))
	y := it(e.db.CreateItem(store.NewItem{ProjectID: away.ID, Title: "别的项目的 2"}))
	startHost(t, e, 0)
	e.svc.SetScope(mcp.ScopeFolder)

	b := runBridged(t, &mcp.Bridge{DataDir: e.dir, KeepAlive: -1, Headers: agentHeaders(filepath.Join(e.dir, "game", "src"), "")}, modernProtocol)
	b.ok("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "在本项目记"}}}, nil)
	b.ok("create_items", map[string]any{"project": "杂务", "items": []map[string]any{{"title": "杂务也行"}}}, nil)
	msg := b.call("create_items", map[string]any{"project": "关卡工具", "items": []map[string]any{{"title": "不行"}}}, nil)
	if !strings.Contains(msg, "permission_denied") || !strings.Contains(msg, "规则恐怖") || !strings.Contains(msg, "关卡工具") || !strings.Contains(msg, "设置 → AI 接入") {
		t.Fatalf("out of scope = %q", msg)
	}
	if msg := b.call("create_items", map[string]any{"project": "杂务", "org": "IndieArk", "items": []map[string]any{{"title": "别的组织的杂务"}}}, nil); !strings.Contains(msg, "permission_denied") {
		t.Fatalf("chores of another organization = %q", msg)
	}

	// Every tool that changes something keeps to the scope.
	before := e.records()
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"create_items", map[string]any{"project": "关卡工具", "items": []map[string]any{{"title": "x"}}}},
		{"update_item", map[string]any{"id": x.ID, "note": "x"}},
		{"set_item_status", map[string]any{"ids": []int64{x.ID}, "status": "doing"}},
		{"update_project", map[string]any{"project": "关卡工具", "description": "x"}},
		{"create_module", map[string]any{"project": "关卡工具", "name": "x"}},
		{"link_items", map[string]any{"before": x.ID, "after": y.ID}},
		{"move_items", map[string]any{"ids": []int64{y.ID}, "anchor": x.ID, "place": "inside"}},
		{"move_items", map[string]any{"ids": []int64{mine.ID}, "project": "关卡工具"}},
		{"trash_items", map[string]any{"ids": []int64{x.ID}}},
	} {
		if msg := b.call(c.tool, c.args, nil); !strings.Contains(msg, "permission_denied") {
			t.Errorf("%s out of scope = %q", c.tool, msg)
		}
	}
	if n := e.records(); n != before {
		t.Fatalf("records %d → %d", before, n)
	}
	if got := it(e.db.Item(x.ID)); got.Note != "" || got.Status != store.StatusTodo || got.UpdatedAt != x.UpdatedAt {
		t.Fatalf("x = %+v", got)
	}
	if got := it(e.db.Item(mine.ID)); got.ProjectID != home.ID {
		t.Fatalf("mine moved to %d", got.ProjectID)
	}

	// The folder the AI gives get_context finds a project, but does not
	// widen the scope.
	var ctx struct {
		Scope          string
		ScopeLabel     string
		MatchedProject *projectV
		Writable       []struct{ Name, Kind string }
	}
	b.ok("get_context", map[string]any{"cwd": filepath.Join(e.dir, "tools")}, &ctx)
	var writable []string
	for _, w := range ctx.Writable {
		writable = append(writable, w.Name)
	}
	slices.Sort(writable)
	if ctx.Scope != "folder" || ctx.ScopeLabel != "只限当前文件夹的项目" || ctx.MatchedProject == nil || ctx.MatchedProject.ID != away.ID ||
		!slices.Equal(writable, []string{"杂务", "规则恐怖"}) {
		t.Fatalf("context = %+v", ctx)
	}

	// A folder no project is bound to: nothing to change; reading is fine.
	stray := runBridged(t, &mcp.Bridge{DataDir: e.dir, KeepAlive: -1, Headers: agentHeaders(os.TempDir(), "")}, modernProtocol)
	if msg := stray.call("update_item", map[string]any{"id": mine.ID, "note": "x"}, nil); !strings.Contains(msg, "没有绑定任何项目") {
		t.Fatalf("from an unbound folder = %q", msg)
	}
	// An app connected over HTTP itself tells no folder: the same.
	info := mustDo[mcp.Info](t)(mcp.ReadInfo(e.dir))
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "codex", Version: "1"}, nil).Connect(context.Background(),
		&sdk.StreamableClientTransport{Endpoint: info.URL(), HTTPClient: &http.Client{Transport: headerRT{"Bearer " + info.Token}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	if msg := callTool(t, cs, "create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "x"}}}, nil); !strings.Contains(msg, "没有绑定任何项目") {
		t.Fatalf("over HTTP = %q", msg)
	}
	if msg := callTool(t, cs, "get_project", map[string]any{"project": "关卡工具"}, nil); msg != "" {
		t.Fatalf("reading over HTTP = %q", msg)
	}

	// Back to all: at once, without connecting again.
	e.svc.SetScope(mcp.ScopeAll)
	b.ok("update_item", map[string]any{"id": x.ID, "note": "现在可以了"}, nil)
	b.ok("get_context", nil, &ctx)
	if ctx.Scope != "all" || ctx.Writable != nil {
		t.Fatalf("context with all = %+v", ctx)
	}
}

// Each conversation knows the items it works on: those it changed and
// those linked to it, before the others.
func TestMCPMine(t *testing.T) {
	const one, two = "0b8a3e52-6f0d-4c3a-9a51-2f0c3d4e5f60", "7c1d2e3f-4a5b-4c6d-8e7f-90a1b2c3d4e5"
	e := newMCPEnv(t, mcp.TierFull)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	it := mustDo[store.Item](t)
	x := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "第一个对话做的"}))
	y := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "第二个对话做的"}))
	linked := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "链接到第一个对话的", Status: store.StatusDoing,
		Deeplink: "claude-session:" + one}))
	users := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "用户自己在做的", Status: store.StatusDoing}))
	startHost(t, e, 0)
	first := runBridged(t, &mcp.Bridge{DataDir: e.dir, KeepAlive: -1, Headers: agentHeaders("", one)}, modernProtocol)
	second := runBridged(t, &mcp.Bridge{DataDir: e.dir, KeepAlive: -1, Headers: agentHeaders("", two)}, legacyProtocol)
	first.ok("set_item_status", map[string]any{"ids": []int64{x.ID}, "status": "doing"}, nil)
	second.ok("set_item_status", map[string]any{"ids": []int64{y.ID}, "status": "doing"}, nil)

	doing := func(b *bridgedApp) (mine, others []int64) {
		t.Helper()
		var out struct {
			Doing []struct {
				ID   int64
				Mine bool
			}
		}
		b.ok("get_context", nil, &out)
		for i, d := range out.Doing {
			if d.Mine {
				if len(others) > 0 {
					t.Fatalf("doing #%d is mine after others: %+v", i, out.Doing)
				}
				mine = append(mine, d.ID)
			} else {
				others = append(others, d.ID)
			}
		}
		slices.Sort(mine)
		slices.Sort(others)
		return mine, others
	}
	sorted := func(ids ...int64) []int64 { slices.Sort(ids); return ids }
	if m, o := doing(first); !slices.Equal(m, sorted(x.ID, linked.ID)) || !slices.Equal(o, sorted(y.ID, users.ID)) {
		t.Fatalf("first: mine %v, others %v", m, o)
	}
	if m, o := doing(second); !slices.Equal(m, []int64{y.ID}) || !slices.Equal(o, sorted(x.ID, linked.ID, users.ID)) {
		t.Fatalf("second: mine %v, others %v", m, o)
	}

	// The second adds to what the user works on; the user undoes it: no
	// longer the second's.
	second.ok("update_item", map[string]any{"id": users.ID, "note": "AI 的补充"}, nil)
	if m, _ := doing(second); !slices.Equal(m, sorted(y.ID, users.ID)) {
		t.Fatalf("second after its note: %v", m)
	}
	last := mustDo[[]store.AIChangeEntry](t)(e.db.AIChanges(store.AIChangeFilter{Limit: 1}))[0]
	if last.AgentSession != "claude-session:"+two {
		t.Fatalf("recorded conversation = %q", last.AgentSession)
	}
	mustDo[store.UndoResult](t)(e.a.UndoAIChange(last.ID, false))
	if m, _ := doing(second); !slices.Equal(m, []int64{y.ID}) {
		t.Fatalf("second after the undo: %v", m)
	}

	// The first conversation goes on the next day, through a new bridge:
	// wrap_up has what it did before, and asks about its own items.
	resumed := runBridged(t, &mcp.Bridge{DataDir: e.dir, KeepAlive: -1, Headers: agentHeaders("", one)}, modernProtocol)
	res, err := resumed.cs.GetPrompt(context.Background(), &sdk.GetPromptParams{Name: "wrap_up"})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Messages[0].Content.(*sdk.TextContent).Text
	ours, others, _ := strings.Cut(text, "其他进行中的")
	if !strings.Contains(ours, "开始「第一个对话做的」") || !strings.Contains(ours, "这次对话在做的") ||
		!strings.Contains(ours, "链接到第一个对话的") || strings.Contains(ours, "第二个对话做的") || !strings.Contains(others, "第二个对话做的") {
		t.Fatalf("wrap_up = %s", text)
	}
}

// create_items does not make what is there already.
func TestMCPDuplicates(t *testing.T) {
	e := newMCPEnv(t, mcp.TierFull)
	game := mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
	it := mustDo[store.Item](t)
	todo := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "切枪卡顿"}))
	it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "Fix Login Bug"}))
	parent := it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "关卡二"}))
	it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "已经修好的问题", Status: store.StatusDone}))
	it(e.db.CreateItem(store.NewItem{ProjectID: game.ID, Title: "武器切换时画面卡顿"}))
	count := func() int { return len(mustDo[[]store.Item](t)(e.db.Items(game.ID))) }
	n := count()
	create := func(items ...map[string]any) map[string]any {
		return map[string]any{"project": "规则恐怖", "items": items}
	}

	// The same title, up to case, spaces and the punctuation at its end:
	// the whole batch is refused, naming the one there.
	msg := e.fails("create_items", create(map[string]any{"title": "好的一条"}, map[string]any{"title": " 切枪卡顿。"}), "duplicate")
	if !strings.Contains(msg, "#"+strconv.FormatInt(todo.ID, 10)) || !strings.Contains(msg, "allowDuplicate") {
		t.Fatalf("refusal = %s", msg)
	}
	e.fails("create_items", create(map[string]any{"title": "fix   login bug."}), "duplicate")
	e.fails("create_items", create(map[string]any{"title": "新的"}, map[string]any{"title": "新的"}), "duplicate")
	if count() != n {
		t.Fatalf("items %d → %d", n, count())
	}
	// Allowed, under another parent, or like one done: made.
	e.ok("create_items", create(map[string]any{"title": "切枪卡顿", "allowDuplicate": true}), nil)
	e.ok("create_items", create(map[string]any{"title": "切枪卡顿", "parent": parent.ID}), nil)
	var out struct {
		Items []struct {
			ID      int64
			Similar []struct{ ID int64 }
		}
	}
	e.ok("create_items", create(map[string]any{"title": "已经修好的问题"}), &out)
	if len(out.Items[0].Similar) != 0 {
		t.Fatalf("like one done: %+v", out.Items)
	}
	// One holding the title of another: made, and named.
	e.ok("create_items", create(map[string]any{"title": "修复武器切换时画面卡顿的问题"}), &out)
	if len(out.Items) != 1 || len(out.Items[0].Similar) != 1 {
		t.Fatalf("alike: %+v", out.Items)
	}
	// The same call sent again, as after a lost answer: refused.
	again := create(map[string]any{"title": "重试时别重复"})
	e.ok("create_items", again, nil)
	e.fails("create_items", again, "duplicate")
	if got := count(); got != n+5 {
		t.Fatalf("items = %d, want %d", got, n+5)
	}
}
