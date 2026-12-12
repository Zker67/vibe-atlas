package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/mcp"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// fakeAppEnv, set, makes the test program stand for the app the bridge
// starts: it writes its arguments to the file the variable names and
// quits.
const fakeAppEnv = "VIBE_ATLAS_TEST_FAKE_APP"

func TestMain(m *testing.M) {
	if mark := os.Getenv(fakeAppEnv); mark != "" {
		_ = os.WriteFile(mark, []byte(strings.Join(os.Args[1:], " ")), 0o600)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// The protocol versions AI apps speak: one with a session, which the app
// closes when idle, and the newest, without.
const (
	legacyProtocol = "2025-11-25"
	modernProtocol = ""
)

// startHost serves e's server over HTTP, closing idle sessions after
// timeout (0 for the app's).
func startHost(t *testing.T, e *mcpEnv, timeout time.Duration) *mcp.Host {
	t.Helper()
	h := mcp.NewHost(e.svc, e.dir, "test")
	h.SessionTimeout = timeout
	if _, err := h.Start(mcp.NewToken()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h
}

// bridgedApp is an AI app connected through a bridge, on memory.
type bridgedApp struct {
	t       *testing.T
	cs      *sdk.ClientSession
	mu      sync.Mutex
	changes int // notifications that the tools changed
	done    chan error
}

func runBridged(t *testing.T, br *mcp.Bridge, protocol string) *bridgedApp {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ct, st := sdk.NewInMemoryTransports()
	br.Stdio = st
	b := &bridgedApp{t: t, done: make(chan error, 1)}
	go func() { b.done <- br.Run(ctx) }()
	client := sdk.NewClient(&sdk.Implementation{Name: "claude-code", Version: "1"}, &sdk.ClientOptions{
		ToolListChangedHandler: func(context.Context, *sdk.ToolListChangedRequest) {
			b.mu.Lock()
			b.changes++
			b.mu.Unlock()
		},
	})
	cs, err := client.Connect(ctx, ct, &sdk.ClientSessionOptions{ProtocolVersion: protocol})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	b.cs = cs
	t.Cleanup(func() {
		cs.Close()
		select {
		case err := <-b.done:
			// The AI app closing its side ends the bridge, without error.
			if err != nil {
				t.Errorf("the bridge ended with %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("the bridge did not end")
		}
		cancel()
	})
	return b
}

func (b *bridgedApp) call(name string, args map[string]any, out any) string {
	b.t.Helper()
	return callTool(b.t, b.cs, name, args, out)
}

func (b *bridgedApp) ok(name string, args map[string]any, out any) {
	b.t.Helper()
	if msg := b.call(name, args, out); msg != "" {
		b.t.Fatalf("%s through the bridge: %s", name, msg)
	}
}

func (b *bridgedApp) tools() []string {
	b.t.Helper()
	res, err := b.cs.ListTools(context.Background(), nil)
	if err != nil {
		b.t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
	}
	slices.Sort(names)
	return names
}

// changed waits a little for the AI app to be told the tools changed, and
// says whether it was.
func (b *bridgedApp) changed() bool {
	for range 50 {
		b.mu.Lock()
		n := b.changes
		b.mu.Unlock()
		if n > 0 {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func (b *bridgedApp) changeCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.changes
}

// An AI app quiet for longer than the app keeps idle sessions: the bridge's
// pings keep its session; without them, the bridge starts a new one at the
// next call. Either way the call goes through.
func TestMCPBridgeSurvivesIdle(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	startHost(t, e, 300*time.Millisecond)

	kept := runBridged(t, &mcp.Bridge{DataDir: e.dir, KeepAlive: 100 * time.Millisecond}, legacyProtocol)
	kept.ok("get_context", nil, nil)
	time.Sleep(time.Second)
	kept.ok("get_context", nil, nil)
	if n := kept.changeCount(); n != 0 {
		t.Fatalf("with pings, the bridge connected again (%d)", n)
	}

	lapsed := runBridged(t, &mcp.Bridge{DataDir: e.dir, KeepAlive: -1}, legacyProtocol)
	lapsed.ok("get_context", nil, nil)
	time.Sleep(time.Second)
	lapsed.ok("get_context", nil, nil)
	if !lapsed.changed() {
		t.Fatal("without pings, the app was not told of the new session")
	}
}

// The app restarts with a new token while the AI app's conversation goes
// on: the next call reaches it again, and the changes made before and
// after are one group.
func TestMCPBridgeReconnects(t *testing.T) {
	for _, protocol := range []string{legacyProtocol, modernProtocol} {
		t.Run("protocol "+protocol, func(t *testing.T) {
			e := newMCPEnv(t, mcp.TierEdit)
			mustDo[store.Project](t)(e.db.CreateProject("规则恐怖"))
			h := startHost(t, e, 0)
			b := runBridged(t, &mcp.Bridge{DataDir: e.dir, KeepAlive: -1}, protocol)
			b.ok("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "重启前"}}}, nil)

			if _, err := h.Start(mcp.NewToken()); err != nil { // as the app does when it starts again
				t.Fatal(err)
			}
			b.ok("create_items", map[string]any{"project": "规则恐怖", "items": []map[string]any{{"title": "重启后"}}}, nil)
			if protocol == legacyProtocol && !b.changed() {
				t.Fatal("the AI app was not told the tools may have changed")
			}
			list := mustDo[[]store.AIChangeEntry](t)(e.db.AIChanges(store.AIChangeFilter{}))
			if len(list) != 2 || list[0].Session == "" || list[0].Session != list[1].Session {
				t.Fatalf("changes = %+v, want one session", list)
			}
			// Still one group in 改动记录: undoing it takes both back.
			res := mustDo[store.UndoResult](t)(e.a.UndoAISession(list[0].Session, false))
			if len(res.Undone) != 2 {
				t.Fatalf("undo session = %+v", res)
			}
		})
	}
}

// AI access is off as the conversation starts: the stand-in lists the
// same tools and says why; once the user turns it on, the next call gets
// through, and once off again, the stand-in answers again.
func TestMCPBridgeRecoversFromStandIn(t *testing.T) {
	e := newMCPEnv(t, mcp.TierOff)
	h := mcp.NewHost(e.svc, e.dir, "test")
	t.Cleanup(h.Close)
	h.Stop() // the app runs with MCP off

	b := runBridged(t, &mcp.Bridge{DataDir: e.dir, KeepAlive: -1}, legacyProtocol)
	full := b.tools()
	if len(full) != 15 {
		t.Fatalf("stand-in tools = %v", full)
	}
	if msg := b.call("get_context", nil, nil); !strings.Contains(msg, "AI 接入没有打开") {
		t.Fatalf("stand-in get_context = %q", msg)
	}
	var g struct{ Text string }
	b.ok("get_guide", map[string]any{"topic": "rules"}, &g) // the guide needs no app
	if !strings.Contains(g.Text, "规则") {
		t.Fatalf("stand-in guide = %q", g.Text)
	}

	e.svc.SetTier(mcp.TierFull)
	if _, err := h.Start(mcp.NewToken()); err != nil {
		t.Fatal(err)
	}
	var out struct{ Tier string }
	b.ok("get_context", nil, &out)
	if out.Tier != "full" || !b.changed() {
		t.Fatalf("after turning on: tier %q, told %v", out.Tier, b.changed())
	}
	if got := b.tools(); !slices.Equal(got, full) {
		t.Fatalf("tools = %v", got)
	}

	h.Stop()
	e.svc.SetTier(mcp.TierOff)
	if msg := b.call("get_context", nil, nil); !strings.Contains(msg, "AI 接入没有打开") {
		t.Fatalf("after turning off: %q", msg)
	}
	select {
	case err := <-b.done:
		t.Fatalf("the bridge ended: %v", err)
	default:
	}
}

// The app does not run: what AI apps send by themselves does not start it,
// a call does.
func TestMCPBridgeStartsAppLazily(t *testing.T) {
	dir := t.TempDir()
	mark := filepath.Join(dir, "started")
	t.Setenv(fakeAppEnv, mark)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b := runBridged(t, &mcp.Bridge{DataDir: dir, Exe: exe, KeepAlive: -1, StartWait: 300 * time.Millisecond}, legacyProtocol)
	if got := b.tools(); len(got) != 15 {
		t.Fatalf("tools = %v", got)
	}
	if _, err := b.cs.ListPrompts(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := os.Stat(mark); !os.IsNotExist(err) {
		t.Fatalf("listing started the app: %v", err)
	}
	msg := b.call("get_context", nil, nil)
	if !strings.Contains(msg, "启动 Vibe Atlas 后等了") {
		t.Fatalf("get_context = %q", msg)
	}
	args, err := os.ReadFile(mark)
	if err != nil || string(args) != mcp.BackgroundArg {
		t.Fatalf("the app was started with %q, %v", args, err)
	}
}

// blockingBackend holds get_context until released, to cut the
// connection under it.
type blockingBackend struct {
	mcpBackend
	reached chan struct{}
	release chan struct{}
}

func (b blockingBackend) AllItems() ([]store.Item, error) {
	b.reached <- struct{}{}
	<-b.release
	return b.mcpBackend.AllItems()
}

// The app goes away while a call waits for it: the call gets an error
// saying so, instead of waiting for ever.
func TestMCPBridgePendingCalls(t *testing.T) {
	e := newMCPEnv(t, mcp.TierRead)
	bb := blockingBackend{mcpBackend: mcpBackend{e.a}, reached: make(chan struct{}, 1), release: make(chan struct{})}
	e.svc = mcp.NewService(bb, "test", mcp.TierRead)
	h := startHost(t, e, 0)
	b := runBridged(t, &mcp.Bridge{DataDir: e.dir, KeepAlive: -1}, legacyProtocol)

	got := make(chan string, 1)
	go func() { got <- b.call("get_context", nil, nil) }()
	<-bb.reached
	go h.Stop() // it waits for the call a while, then cuts it
	select {
	case msg := <-got:
		if !strings.Contains(msg, "刚刚重启或断开") {
			t.Fatalf("the waiting call got %q", msg)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the waiting call got nothing")
	}
	close(bb.release)
}
