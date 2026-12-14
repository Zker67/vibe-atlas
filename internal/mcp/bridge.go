package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/sessions"
)

// BackgroundArg starts the app in the tray, without its main window: how
// the bridge starts it.
const BackgroundArg = "--background"

// ErrDisabled is returned while the app runs with AI access off.
var ErrDisabled = errors.New("Vibe Atlas 的 AI 接入没有打开：请用户在 Vibe Atlas 的 设置 → AI 接入 里选择权限（只读 / 可改内容 / 完全）后再试")

// startWait is how long the bridge waits for the app it started.
const startWait = 15 * time.Second

// The bridge's timing.
const (
	// keepAlive is how often the bridge pings the app, to keep the session
	// of an AI app that speaks a protocol with sessions while it is quiet.
	keepAlive = 5 * time.Minute
	// lookEvery is how often, at most, the bridge looks for the app again
	// while the stand-in answers requests that do not start the app.
	lookEvery = 2 * time.Second
	// ownWait is how long the bridge waits for the answer to a request of
	// its own: a ping, or initialize again.
	ownWait = 10 * time.Second
)

// Methods the bridge looks at.
const (
	methodInitialize  = "initialize"
	methodInitialized = "notifications/initialized"
	methodCancelled   = "notifications/cancelled"
	methodListen      = "subscriptions/listen"
)

// startsApp tells whether a request starts the app when it does not run:
// those the user means, not the ones AI apps send by themselves (listing
// tools, pinging), so that the app the user quit stays quit.
func startsApp(method string) bool { return method == "tools/call" || method == "prompts/get" }

// errGone is what the AI app gets for a call the app did not answer before
// the connection to it broke.
const errGone = "Vibe Atlas 刚刚重启或断开了，没等到这次调用的结果，请重试（写入类的调用可能已经生效，重试前可以先读一下确认）"

// errVersion ends the bridge: the app, reached again, speaks another
// protocol version than the AI app settled on; the AI app starts the
// bridge again.
var errVersion = errors.New("重新连接后 Vibe Atlas 的协议版本变了")

// Bridge connects an AI app, on stdio, to the running app's server, for as
// long as the AI app keeps it: it passes the messages both ways, and when
// the app quits, restarts or turns MCP off and on, it reaches it again at
// the next request, without the AI app noticing. Until it reaches it, a
// stand-in with the same tools says why the app cannot be reached. exe is
// the app's program.
type Bridge struct {
	DataDir string
	Exe     string
	// Stdio is the AI app's side; nil for the process's stdin and stdout.
	Stdio sdk.Transport
	// Headers go with every request to the app: AgentHeaders.
	Headers http.Header
	// KeepAlive is how often to ping the app while the AI app is quiet: 0
	// for every five minutes, below 0 for never.
	KeepAlive time.Duration
	// StartWait is how long to wait for the app it started: 0 for 15
	// seconds.
	StartWait time.Duration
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

// Run passes messages until the AI app closes its side, which ends the
// bridge with nil.
func (b *Bridge) Run(ctx context.Context) error {
	stdio := b.Stdio
	if stdio == nil {
		stdio = &sdk.StdioTransport{}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	down, err := stdio.Connect(ctx)
	if err != nil {
		return err
	}
	headers := b.Headers.Clone()
	if headers == nil {
		headers = http.Header{}
	}
	// The changes made through this bridge are one group, however often it
	// connects again.
	headers.Set(HeaderBridge, newSessionID())
	l := &link{b: b, ctx: ctx, down: down, headers: headers,
		pending: map[jsonrpc.ID]pendingCall{}, own: map[jsonrpc.ID]chan *jsonrpc.Response{}}
	defer l.close()
	every := b.KeepAlive
	if every == 0 {
		every = keepAlive
	}
	if every > 0 {
		go l.keepAlive(every)
	}
	for {
		msg, err := down.Read(ctx)
		if err != nil {
			return nil // the AI app closed it
		}
		if err := l.fromDown(msg); err != nil {
			return err
		}
	}
}

// upstream is what the bridge passes the AI app's requests to: the app's
// server, or the stand-in.
type upstream struct {
	conn sdk.Connection
	// real is set for the app's server.
	real bool
	// stand is the stand-in's server, nil for the app's.
	stand *Service
	// gen tells the upstreams apart: each one the bridge connects to has a
	// greater one.
	gen  int
	done chan struct{} // closed once nothing more comes from it
	stop func()
	once sync.Once
}

func (u *upstream) close() { u.once.Do(func() { go u.stop() }) }

// pendingCall is a call of the AI app passed to the upstream gen, waiting
// for its answer.
type pendingCall struct {
	gen int
	req *jsonrpc.Request
}

// link is the state of a running bridge.
type link struct {
	b       *Bridge
	ctx     context.Context
	down    sdk.Connection
	headers http.Header

	downMu sync.Mutex // one write to the AI app at a time

	// upMu is held while writing to the upstream or replacing it.
	upMu   sync.Mutex
	looked time.Time // when the bridge last looked for the app

	mu      sync.Mutex
	up      *upstream
	broken  bool // the upstream broke: the next request reaches the app again
	gen     int
	seq     int
	pending map[jsonrpc.ID]pendingCall
	own     map[jsonrpc.ID]chan *jsonrpc.Response
	// init and initialized are the AI app's handshake, for a protocol with
	// one, which a new upstream gets again; version is the protocol version
	// it settled on.
	init, initialized *jsonrpc.Request
	version           string
}

func (l *link) close() {
	l.mu.Lock()
	up := l.up
	l.mu.Unlock()
	if up != nil {
		up.once.Do(up.stop)
	}
}

// fromDown handles a message of the AI app. It fails only when the bridge
// cannot go on.
func (l *link) fromDown(msg jsonrpc.Message) error {
	switch m := msg.(type) {
	case *jsonrpc.Response: // to a request of the app's server
		l.toUp(m)
	case *jsonrpc.Request:
		if !m.IsCall() {
			switch m.Method {
			case methodInitialized:
				l.mu.Lock()
				l.initialized = m
				l.mu.Unlock()
			case methodCancelled:
				l.forget(m.Params)
			}
			l.toUp(m)
			return nil
		}
		if m.Method == methodInitialize {
			l.mu.Lock()
			l.init = m
			l.mu.Unlock()
		}
		return l.forward(m)
	}
	return nil
}

// forward passes a call of the AI app to the upstream, reaching the app
// again first when the upstream broke. A call the app did not take goes
// once more, to the app reached again; one cut off after it was sent may
// have been done, and gets an error instead.
func (l *link) forward(req *jsonrpc.Request) error {
	l.upMu.Lock()
	defer l.upMu.Unlock()
	why := errGone
	for range 2 {
		up, err := l.ensure(startsApp(req.Method), req.Method == methodInitialize)
		if err != nil {
			return err
		}
		l.mu.Lock()
		l.pending[req.ID] = pendingCall{gen: up.gen, req: req}
		l.mu.Unlock()
		err = up.conn.Write(l.ctx, req)
		if err == nil {
			return nil
		}
		l.mu.Lock()
		delete(l.pending, req.ID)
		l.mu.Unlock()
		l.gone(up.gen)
		var nt *notTaken
		if !errors.As(err, &nt) {
			break
		}
		why = "连不上 Vibe Atlas：" + nt.Error()
	}
	l.replyError(req.ID, why)
	return nil
}

// toUp passes a message that wants no answer to the upstream, if it is
// there.
func (l *link) toUp(msg jsonrpc.Message) {
	l.upMu.Lock()
	defer l.upMu.Unlock()
	l.mu.Lock()
	up, broken := l.up, l.broken
	l.mu.Unlock()
	if up == nil || broken {
		return
	}
	if err := up.conn.Write(l.ctx, msg); err != nil {
		l.gone(up.gen)
	}
}

// forget drops the call notifications/cancelled cancels: no answer comes.
func (l *link) forget(params json.RawMessage) {
	var p struct {
		RequestID any `json:"requestId"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	id, err := jsonrpc.MakeID(p.RequestID)
	if err != nil {
		return
	}
	l.mu.Lock()
	delete(l.pending, id)
	l.mu.Unlock()
}

// ensure returns the upstream to pass a request to, reaching the app when
// the upstream broke, or, on the stand-in, when the app may be there now:
// at every request that starts the app (start), at others every lookEvery.
// Without the app, the stand-in answers. initializing is set for the AI
// app's own initialize, which needs no replay. upMu is held.
func (l *link) ensure(start, initializing bool) (*upstream, error) {
	l.mu.Lock()
	up, broken := l.up, l.broken
	l.mu.Unlock()
	if up != nil && !broken {
		if up.real || !start && time.Since(l.looked) < lookEvery {
			return up, nil
		}
	}
	l.looked = time.Now()
	info, why := l.b.find(start)
	if why == nil {
		nu, err := l.dial(info)
		if err == nil {
			if err = l.attach(nu, !initializing); err == nil {
				return nu, nil
			}
			if errors.Is(err, errVersion) {
				return nil, err
			}
		}
		why = fmt.Errorf("连不上 Vibe Atlas：%w", err)
	}
	if up != nil && !broken && up.stand != nil {
		up.stand.SetDown(why)
		return up, nil
	}
	nu, err := l.standIn(why)
	if err == nil {
		err = l.attach(nu, !initializing)
	}
	if err != nil {
		return nil, fmt.Errorf("没能启动替代服务：%w", err)
	}
	return nu, nil
}

// dial connects to the app's server.
func (l *link) dial(info Info) (*upstream, error) {
	client := &http.Client{Transport: bearer{token: info.Token, next: http.DefaultTransport, extra: l.headers}}
	conn, err := (&sdk.StreamableClientTransport{Endpoint: info.URL(), HTTPClient: client, MaxRetries: 3}).Connect(l.ctx)
	if err != nil {
		return nil, err
	}
	return &upstream{conn: conn, real: true, done: make(chan struct{}), stop: func() { conn.Close() }}, nil
}

// standIn serves, in this process, a server with the app's tools that says
// why the app cannot be reached.
func (l *link) standIn(why error) (*upstream, error) {
	svc := NewStandIn("", why)
	ct, st := sdk.NewInMemoryTransports()
	ctx, cancel := context.WithCancel(l.ctx)
	ss, err := svc.Server().Connect(ctx, st, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	conn, err := ct.Connect(ctx)
	if err != nil {
		ss.Close()
		cancel()
		return nil, err
	}
	return &upstream{conn: conn, stand: svc, done: make(chan struct{}), stop: func() {
		conn.Close()
		ss.Close()
		cancel()
	}}, nil
}

// attach makes nu the upstream: with replay, it gives nu the AI app's
// handshake first, if it had one. The calls the one before had not
// answered get an error, but for the AI app's subscriptions, which go on
// on nu; the AI app is told the lists of tools, prompts and resources may
// have changed.
func (l *link) attach(nu *upstream, replay bool) error {
	l.mu.Lock()
	l.gen++
	nu.gen = l.gen
	init, initialized := l.init, l.initialized
	l.mu.Unlock()
	go l.read(nu)
	if replay && init != nil {
		if err := l.replay(nu, init, initialized); err != nil {
			nu.close()
			return err
		}
	}
	l.mu.Lock()
	old := l.up
	l.up, l.broken = nu, false
	var moved []pendingCall
	if old != nil {
		for id, p := range l.pending {
			if p.gen == old.gen {
				moved = append(moved, p)
				delete(l.pending, id)
			}
		}
	}
	l.mu.Unlock()
	if old == nil {
		return nil
	}
	old.close()
	for _, p := range moved {
		if p.req.Method == methodListen {
			l.mu.Lock()
			l.pending[p.req.ID] = pendingCall{gen: nu.gen, req: p.req}
			l.mu.Unlock()
			if nu.conn.Write(l.ctx, p.req) == nil {
				continue
			}
			l.mu.Lock()
			delete(l.pending, p.req.ID)
			l.mu.Unlock()
		}
		l.replyError(p.req.ID, errGone)
	}
	for _, method := range []string{"notifications/tools/list_changed", "notifications/prompts/list_changed", "notifications/resources/list_changed"} {
		l.toDown(&jsonrpc.Request{Method: method})
	}
	return nil
}

// replay gives nu the AI app's handshake: initialize, under an id of the
// bridge's, whose answer the AI app does not get, then initialized.
func (l *link) replay(nu *upstream, init, initialized *jsonrpc.Request) error {
	id, ch := l.expect()
	if err := nu.conn.Write(l.ctx, &jsonrpc.Request{ID: id, Method: init.Method, Params: init.Params}); err != nil {
		l.unexpect(id)
		return err
	}
	res, err := l.await(nu, id, ch)
	if err != nil {
		return err
	}
	if res.Error != nil {
		return res.Error
	}
	l.mu.Lock()
	want := l.version
	l.mu.Unlock()
	if got := protocolVersion(res.Result); want != "" && got != want {
		return fmt.Errorf("%w：之前是 %s，现在是 %s", errVersion, want, got)
	}
	if initialized != nil {
		return nu.conn.Write(l.ctx, initialized)
	}
	return nil
}

func protocolVersion(result json.RawMessage) string {
	var r struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(result, &r)
	return r.ProtocolVersion
}

// read passes what up sends to the AI app, as long as up is the upstream,
// until it breaks.
func (l *link) read(up *upstream) {
	defer close(up.done)
	for {
		msg, err := up.conn.Read(l.ctx)
		if err != nil {
			l.gone(up.gen)
			return
		}
		switch m := msg.(type) {
		case *jsonrpc.Response:
			l.mu.Lock()
			if ch, ok := l.own[m.ID]; ok {
				delete(l.own, m.ID)
				l.mu.Unlock()
				ch <- m
				continue
			}
			p, ok := l.pending[m.ID]
			ok = ok && p.gen == up.gen
			if ok {
				delete(l.pending, m.ID)
				if l.init != nil && m.ID == l.init.ID && l.version == "" {
					l.version = protocolVersion(m.Result)
				}
			}
			l.mu.Unlock()
			if ok {
				l.toDown(m)
			}
		case *jsonrpc.Request:
			l.mu.Lock()
			current := l.up == up
			l.mu.Unlock()
			if current {
				l.toDown(m)
			}
		}
	}
}

// gone marks the upstream gen broken, if it still is the upstream: it is
// closed, and the calls it had not answered get an error, but for the AI
// app's subscriptions, which go on on the next one.
func (l *link) gone(gen int) {
	l.mu.Lock()
	up := l.up
	if up == nil || up.gen != gen || l.broken {
		l.mu.Unlock()
		return
	}
	l.broken = true
	var failed []jsonrpc.ID
	for id, p := range l.pending {
		if p.gen == gen && p.req.Method != methodListen {
			failed = append(failed, id)
			delete(l.pending, id)
		}
	}
	l.mu.Unlock()
	up.close()
	for _, id := range failed {
		l.replyError(id, errGone)
	}
}

// keepAlive pings the app every so often, for an AI app that speaks a
// protocol with sessions: the app closes those left idle. A ping that
// fails marks the upstream broken; it never starts the app.
func (l *link) keepAlive(every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-t.C:
			l.ping()
		}
	}
}

func (l *link) ping() {
	l.upMu.Lock()
	l.mu.Lock()
	up, broken, sessions := l.up, l.broken, l.init != nil
	l.mu.Unlock()
	if up == nil || broken || !up.real || !sessions {
		l.upMu.Unlock()
		return
	}
	id, ch := l.expect()
	err := up.conn.Write(l.ctx, &jsonrpc.Request{ID: id, Method: "ping"})
	l.upMu.Unlock()
	if err != nil {
		l.unexpect(id)
		l.gone(up.gen)
		return
	}
	if _, err := l.await(up, id, ch); err != nil {
		l.gone(up.gen)
	}
}

// ownPrefix starts the ids of the bridge's own requests.
const ownPrefix = "vibe-atlas-bridge-"

// expect makes an id for a request of the bridge's own, and the channel
// its answer comes on.
func (l *link) expect() (jsonrpc.ID, chan *jsonrpc.Response) {
	ch := make(chan *jsonrpc.Response, 1)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	id, _ := jsonrpc.MakeID(ownPrefix + strconv.Itoa(l.seq)) // a string is always an id
	l.own[id] = ch
	return id, ch
}

func (l *link) unexpect(id jsonrpc.ID) {
	l.mu.Lock()
	delete(l.own, id)
	l.mu.Unlock()
}

// await waits for the answer to the bridge's request id on up.
func (l *link) await(up *upstream, id jsonrpc.ID, ch chan *jsonrpc.Response) (*jsonrpc.Response, error) {
	t := time.NewTimer(ownWait)
	defer t.Stop()
	select {
	case res := <-ch:
		return res, nil
	case <-up.done:
		l.unexpect(id)
		return nil, errors.New("Vibe Atlas 断开了")
	case <-t.C:
		l.unexpect(id)
		return nil, errors.New("Vibe Atlas 没有回应")
	case <-l.ctx.Done():
		l.unexpect(id)
		return nil, l.ctx.Err()
	}
}

func (l *link) toDown(msg jsonrpc.Message) {
	l.downMu.Lock()
	defer l.downMu.Unlock()
	_ = l.down.Write(l.ctx, msg) // the AI app gone, Run ends at its next read
}

func (l *link) replyError(id jsonrpc.ID, msg string) {
	l.toDown(&jsonrpc.Response{ID: id, Error: &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: msg}})
}

// find finds the running app's server; with start, it starts the app when
// it does not run.
func (b *Bridge) find(start bool) (Info, error) {
	info, err := ReadInfo(b.DataDir)
	if err == nil && processAlive(info.PID) {
		if !info.Enabled {
			return info, ErrDisabled
		}
		if healthy(info) {
			return info, nil
		}
	}
	if !start || b.Exe == "" {
		return info, errNoInfo
	}
	if err := startApp(b.Exe); err != nil {
		return info, fmt.Errorf("没能启动 Vibe Atlas：%w", err)
	}
	wait := b.StartWait
	if wait <= 0 {
		wait = startWait
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		info, err := ReadInfo(b.DataDir)
		if err != nil || !processAlive(info.PID) {
			continue
		}
		if !info.Enabled {
			return info, ErrDisabled
		}
		if healthy(info) {
			return info, nil
		}
	}
	return info, fmt.Errorf("启动 Vibe Atlas 后等了 %s，它的 AI 接入还没有就绪", wait.Round(time.Second))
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
