package mcp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// InfoFile is the file in the data folder where the running app says
// whether it serves MCP, and where: what the bridge reads.
const InfoFile = "mcp.json"

// DefaultPort is the port the app serves MCP on unless it is taken.
const DefaultPort = 47767

// Info is what InfoFile holds.
type Info struct {
	// PID is the running app's process.
	PID int `json:"pid"`
	// Enabled is false while the user has MCP off: then there is no
	// port or token.
	Enabled bool   `json:"enabled"`
	Port    int    `json:"port,omitempty"`
	Token   string `json:"token,omitempty"`
	Version string `json:"version"`
}

// URL is the endpoint of the server.
func (i Info) URL() string { return "http://127.0.0.1:" + strconv.Itoa(i.Port) + "/mcp" }

// ReadInfo reads InfoFile in dataDir.
func ReadInfo(dataDir string) (Info, error) {
	var i Info
	b, err := os.ReadFile(filepath.Join(dataDir, InfoFile))
	if err != nil {
		return i, err
	}
	return i, json.Unmarshal(b, &i)
}

func writeInfo(dataDir string, i Info) error {
	b, err := json.MarshalIndent(i, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dataDir, InfoFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// NewToken makes a token for the HTTP endpoint.
func NewToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// sessionTimeout is how long a session of an AI app that speaks a protocol
// with sessions stays without a request before the server closes it. The
// bridge pings well within it; an AI app connected over HTTP itself starts
// a new one, as the protocol has it.
const sessionTimeout = 30 * time.Minute

// Host serves a Service on 127.0.0.1 over Streamable HTTP, for the
// requests that carry its token, and keeps InfoFile up to date.
type Host struct {
	svc     *Service
	dataDir string
	version string
	// SessionTimeout replaces sessionTimeout, for tests; set it before
	// Start.
	SessionTimeout time.Duration

	mu    sync.Mutex
	srv   *http.Server
	port  int
	token string
}

// NewHost makes a host for svc, keeping InfoFile in dataDir. version is
// the app's.
func NewHost(svc *Service, dataDir, version string) *Host {
	return &Host{svc: svc, dataDir: dataDir, version: version}
}

// Start serves on DefaultPort, or on any free port when it is taken,
// with token; when serving already, it serves again with this token.
func (h *Host) Start(token string) (int, error) {
	h.Stop()
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(DefaultPort)))
	if err != nil {
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return 0, fmt.Errorf("没能在本机开启 AI 接入的端口：%w", err)
		}
	}
	port := ln.Addr().(*net.TCPAddr).Port
	srv := &http.Server{Handler: h.handler(token), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	h.mu.Lock()
	h.srv, h.port, h.token = srv, port, token
	h.mu.Unlock()
	return port, writeInfo(h.dataDir, Info{PID: os.Getpid(), Enabled: true, Port: port, Token: token, Version: h.version})
}

// Stop stops serving, and tells the bridge MCP is off.
func (h *Host) Stop() {
	h.mu.Lock()
	srv := h.srv
	h.srv, h.port, h.token = nil, 0, ""
	h.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
		_ = srv.Close()
	}
	_ = writeInfo(h.dataDir, Info{PID: os.Getpid(), Enabled: false, Version: h.version})
}

// Close stops serving and removes InfoFile, as the app quits.
func (h *Host) Close() {
	h.Stop()
	_ = os.Remove(filepath.Join(h.dataDir, InfoFile))
}

// Port is the port served on, or 0.
func (h *Host) Port() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.port
}

// maxBody is the most a request may carry.
const maxBody = 1 << 20

func (h *Host) handler(token string) http.Handler {
	timeout := h.SessionTimeout
	if timeout <= 0 {
		timeout = sessionTimeout
	}
	mcp := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return h.svc.Server() }, &sdk.StreamableHTTPOptions{
		SessionTimeout:      timeout,
		MaxRequestBodyBytes: maxBody,
	})
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"name": "vibe-atlas", "version": h.version, "tier": h.svc.Tier()})
	})
	want := []byte("Bearer " + token)
	authed := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="vibe-atlas"`)
			http.Error(w, "需要 Vibe Atlas 的 AI 接入 token", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
	// Pages in a browser may not call it; AI apps send no Origin.
	return http.NewCrossOriginProtection().Handler(authed)
}

// errNoInfo is returned when the app does not run, as far as InfoFile
// tells.
var errNoInfo = errors.New("Vibe Atlas 没有在运行")

// bearer adds the token to every request.
type bearer struct {
	token string
	next  http.RoundTripper
	// extra are headers to add, such as those of AgentHeaders.
	extra http.Header
}

// notTaken is the error of a request the app did not take: it was not
// reached, or it refused the token (the app was set up again) or the
// session (it restarted, or let the session go). Such a request may go
// again, to the app reached again, without being done twice; one cut off
// after it was sent may have been done.
type notTaken struct{ why string }

func (e *notTaken) Error() string { return e.why }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	for k, v := range b.extra {
		r.Header[k] = v
	}
	res, err := b.next.RoundTrip(r)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return nil, &notTaken{err.Error()}
		}
		return nil, err
	}
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusNotFound {
		res.Body.Close()
		return nil, &notTaken{"Vibe Atlas 拒绝了这次请求：" + res.Status}
	}
	return res, nil
}

// healthy tells whether the server in i answers.
func healthy(i Info) bool {
	if !i.Enabled || i.Port == 0 {
		return false
	}
	c := &http.Client{Timeout: 2 * time.Second, Transport: bearer{token: i.Token, next: http.DefaultTransport}, CheckRedirect: noRedirect}
	res, err := c.Get("http://127.0.0.1:" + strconv.Itoa(i.Port) + "/health")
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}
