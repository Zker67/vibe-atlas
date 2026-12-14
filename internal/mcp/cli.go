package mcp

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/sessions"
)

// ErrorMeta is the structured version of the tool's error in result._meta.
const ErrorMeta = "vibe-atlas/error"

const cliPrefix = "vibe-atlas-cli/"

func isCLI(name string) bool { return strings.HasPrefix(name, cliPrefix) }

// option renders the argument as the caller supplies it.
func (c *call) option(field, flag string) string {
	if isCLI(c.client) {
		return "--" + flag
	}
	return field
}

// CLIHeaders returns the request headers and the client name. Commands
// are grouped by a real agent conversation or a user-selected name.
// An explicit name starts a separate group even inside
// an agent, so mine and wrap_up must not fall back to its ambient thread.
// Without either identity the command stands alone.
func CLIHeaders(session string) (http.Header, string) {
	h := AgentHeaders()
	// Attribution survives a named group, but the actual conversation link
	// must not be sent with it or used for mine, wrap-up or --link-session.
	link := h.Get(HeaderAgentSession)
	name := "terminal"
	switch src, _, _ := sessions.Parse(link); src {
	case sessions.Claude:
		name = "claude"
	case sessions.Codex:
		name = "codex"
	}
	key := ""
	if session != "" {
		key = "named/" + session
		h.Del(HeaderAgentSession)
	} else if link != "" {
		key = "agent/" + link
	}
	if key != "" {
		id := sha256.Sum256([]byte("vibe-atlas/cli/" + key))
		h.Set(HeaderBridge, fmt.Sprintf("%x", id[:16]))
	}
	return h, cliPrefix + name
}

func noRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

// ConnectCLI discovers the same endpoint as the stdio bridge. A CLI process
// sends one tool call or prompt, never replays it, and closes the session.
func (b *Bridge) ConnectCLI(ctx context.Context, version, name string, start bool) (*sdk.ClientSession, error) {
	info, err := b.find(start)
	if err != nil {
		return nil, err
	}
	client := sdk.NewClient(&sdk.Implementation{Name: name, Version: version}, nil)
	tr := &sdk.StreamableClientTransport{
		Endpoint: info.URL(),
		HTTPClient: &http.Client{
			Transport:     bearer{token: info.Token, next: http.DefaultTransport, extra: b.Headers},
			CheckRedirect: noRedirect,
			Timeout:       30 * time.Second,
		},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}
	return client.Connect(ctx, tr, nil)
}
