package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/sessions"
)

// BackgroundArg starts the app in the tray, without its main window: how
// the bridge starts it.
const BackgroundArg = "--background"

// errDisabled is returned while the app runs with MCP off.
var errDisabled = errors.New("Vibe Atlas 的 AI 接入没有打开：请用户在 Vibe Atlas 的 设置 → AI 接入 里选择权限（只读 / 可改内容 / 完全）后再试")

// startWait is how long the bridge waits for the app it started.
var startWait = 15 * time.Second

// Bridge connects an AI app, on stdio, to the running app's server: it
// starts the app in the tray when it does not run, then passes messages
// both ways. exe is the app's program.
type Bridge struct {
	DataDir string
	Exe     string
	// Stdio is the AI app's side; nil for the process's stdin and stdout.
	Stdio sdk.Transport
	// Headers go with every request to the app: AgentHeaders.
	Headers http.Header
}

// AgentHeaders tells the app about the AI app that started the bridge:
// the folder it works in, and its conversation when it says so in the
// environment (Claude Code sets CLAUDE_CODE_SESSION_ID for the servers it
// starts; CODEX_THREAD_ID is taken too, should Codex pass it).
func AgentHeaders() http.Header {
	h := http.Header{}
	if cwd, err := os.Getwd(); err == nil {
		h.Set(HeaderCwd, url.PathEscape(cwd))
	}
	for _, e := range []struct {
		env string
		src sessions.Source
	}{{"CLAUDE_CODE_SESSION_ID", sessions.Claude}, {"CODEX_THREAD_ID", sessions.Codex}} {
		link := sessions.Link(e.src, os.Getenv(e.env))
		if _, _, ok := sessions.Parse(link); ok && os.Getenv(e.env) != "" {
			h.Set(HeaderAgentSession, link)
			break
		}
	}
	return h
}

// Run connects, and passes messages until either side closes. When it
// cannot reach the app, it serves a stand-in server whose instructions and
// tool say why, so the AI app can tell the user.
func (b *Bridge) Run(ctx context.Context) error {
	stdio := b.Stdio
	if stdio == nil {
		stdio = &sdk.StdioTransport{}
	}
	info, err := b.reach()
	if err != nil {
		return standIn(ctx, stdio, err)
	}
	client := &http.Client{Transport: bearer{token: info.Token, next: http.DefaultTransport, extra: b.Headers}}
	up, err := (&sdk.StreamableClientTransport{Endpoint: info.URL(), HTTPClient: client, MaxRetries: 3}).Connect(ctx)
	if err != nil {
		return standIn(ctx, stdio, fmt.Errorf("连不上 Vibe Atlas：%w", err))
	}
	down, err := stdio.Connect(ctx)
	if err != nil {
		up.Close()
		return err
	}
	var once sync.Once
	done := make(chan error, 2)
	stop := func(err error) {
		once.Do(func() {
			down.Close()
			up.Close()
		})
		done <- err
	}
	pump := func(from, to sdk.Connection) {
		for {
			msg, err := from.Read(ctx)
			if err != nil {
				stop(err)
				return
			}
			if err := to.Write(ctx, msg); err != nil {
				stop(err)
				return
			}
		}
	}
	go pump(down, up)
	go pump(up, down)
	<-done // either side closing ends the bridge
	return nil
}

// reach finds the running app's server, starting the app when it does not
// run.
func (b *Bridge) reach() (Info, error) {
	info, err := ReadInfo(b.DataDir)
	if err == nil && processAlive(info.PID) {
		if !info.Enabled {
			return info, errDisabled
		}
		if healthy(info) {
			return info, nil
		}
	}
	if b.Exe == "" {
		return info, errNoInfo
	}
	if err := startApp(b.Exe); err != nil {
		return info, fmt.Errorf("没能启动 Vibe Atlas：%w", err)
	}
	deadline := time.Now().Add(startWait)
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		info, err := ReadInfo(b.DataDir)
		if err != nil || !processAlive(info.PID) {
			continue
		}
		if !info.Enabled {
			return info, errDisabled
		}
		if healthy(info) {
			return info, nil
		}
	}
	return info, fmt.Errorf("启动 Vibe Atlas 后等了 %d 秒，它的 AI 接入还没有就绪", int(startWait.Seconds()))
}

// startApp starts the app in the tray, apart from this process: closing
// the bridge leaves it running.
func startApp(exe string) error {
	cmd := exec.Command(exe, BackgroundArg)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// standIn serves, on stdio, a server that says why the app cannot be
// reached, until the AI app closes it.
func standIn(ctx context.Context, stdio sdk.Transport, why error) error {
	msg := why.Error()
	s := sdk.NewServer(&sdk.Implementation{Name: "vibe-atlas", Title: "Vibe Atlas"}, &sdk.ServerOptions{
		Instructions: "Vibe Atlas 现在用不了：" + msg,
	})
	sdk.AddTool(s, &sdk.Tool{Name: "get_context", Description: "Vibe Atlas 现在用不了，调用它查看原因。", Annotations: readOnly("当前情况")},
		func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
			return nil, nil, why
		})
	err := s.Run(ctx, stdio)
	if err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "vibe-atlas mcp:", msg)
	}
	return nil
}
