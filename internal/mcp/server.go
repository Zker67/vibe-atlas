package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Service is the MCP server of the running app: its tools, which follow
// the tier, its guide and the AI apps connected to it.
type Service struct {
	b       Backend
	server  *sdk.Server
	mu      sync.Mutex
	tier    Tier
	clients map[*sdk.ServerSession]Client
	tools   []tool
}

// Client is an AI app connected to the server.
type Client struct {
	// Name is the name the app gave itself, such as claude-code.
	Name string `json:"name"`
	// Since is when it connected, in Unix milliseconds.
	Since int64 `json:"since"`
	// session names the connection in the changes it makes.
	session string
}

// Headers the bridge adds to its requests, telling the app about the AI
// app that started it.
const (
	// HeaderAgentSession is the AI app's own conversation, as a link of
	// internal/sessions (claude-session:<id>), when it tells it.
	HeaderAgentSession = "X-Vibe-Atlas-Agent-Session"
	// HeaderCwd is the folder the AI app works in, URL-escaped.
	HeaderCwd = "X-Vibe-Atlas-Cwd"
)

// tool is a tool to register while the tier allows it.
type tool struct {
	name string
	add  func(*sdk.Server)
}

// call is what a tool handler gets besides its input.
type call struct {
	s       *Service
	client  string
	session string
	tier    Tier
	// agentSession is the link to the AI app's conversation, and cwd the
	// folder it works in, when the bridge told them; else "".
	agentSession, cwd string
}

// NewService makes the server, with the tools tier allows. version is the
// app's.
func NewService(b Backend, version string, tier Tier) *Service {
	s := &Service{b: b, clients: map[*sdk.ServerSession]Client{}}
	s.server = sdk.NewServer(&sdk.Implementation{Name: "vibe-atlas", Title: "Vibe Atlas", Version: version}, &sdk.ServerOptions{
		Instructions:       Instructions,
		InitializedHandler: func(_ context.Context, req *sdk.InitializedRequest) { s.clientOf(req.Session) },
		// Tools and prompts come and go with the tier: the apps are told.
		Capabilities: &sdk.ServerCapabilities{
			Tools:   &sdk.ToolCapabilities{ListChanged: true},
			Prompts: &sdk.PromptCapabilities{ListChanged: true},
		},
	})
	s.addGuide()
	s.tools = append(readTools(s), writeTools(s)...)
	s.SetTier(tier)
	return s
}

// clientOf returns the AI app connected on ss, kept the first time.
func (s *Service) clientOf(ss *sdk.ServerSession) Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.clients[ss]; ok {
		return c
	}
	c := Client{Name: "AI", Since: time.Now().UnixMilli(), session: newSessionID()}
	if p := ss.InitializeParams(); p != nil && p.ClientInfo != nil && p.ClientInfo.Name != "" {
		c.Name = p.ClientInfo.Name
	}
	s.clients[ss] = c
	return c
}

func newSessionID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// newCall is what a handler gets for a request on ss with header h.
func (s *Service) newCall(ss *sdk.ServerSession, h http.Header, tier Tier) *call {
	cl := s.clientOf(ss)
	c := &call{s: s, tier: tier, client: cl.Name, session: cl.session}
	if h != nil {
		c.agentSession = h.Get(HeaderAgentSession)
		if cwd, err := url.PathUnescape(h.Get(HeaderCwd)); err == nil {
			c.cwd = cwd
		}
	}
	return c
}

func header(extra *sdk.RequestExtra) http.Header {
	if extra == nil {
		return nil
	}
	return extra.Header
}

// Server is the MCP server, to serve on a transport.
func (s *Service) Server() *sdk.Server { return s.server }

// Tier is how far AI apps may go now.
func (s *Service) Tier() Tier {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tier
}

// SetTier lets AI apps go as far as t: the server lists the tools t
// allows, and the apps connected are told.
func (s *Service) SetTier(t Tier) {
	s.mu.Lock()
	s.tier = t
	s.mu.Unlock()
	allowed := ToolsOf(t)
	var gone []string
	for _, x := range s.tools {
		if !slices.Contains(allowed, x.name) {
			gone = append(gone, x.name)
		}
	}
	s.server.RemoveTools(gone...)
	for _, x := range s.tools {
		if slices.Contains(allowed, x.name) {
			x.add(s.server)
		}
	}
	s.setPrompts(t)
}

// Clients lists the AI apps connected now, the earliest first.
func (s *Service) Clients() []Client {
	live := map[*sdk.ServerSession]bool{}
	for ss := range s.server.Sessions() {
		live[ss] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Client
	for ss, c := range s.clients {
		if live[ss] {
			out = append(out, c)
		} else {
			delete(s.clients, ss)
		}
	}
	slices.SortFunc(out, func(a, b Client) int { return int(a.Since - b.Since) })
	return out
}

// addTool makes the tool to register: its handler checks the tier again
// when called, and gets the name of the calling app.
func addTool[In, Out any](s *Service, t *sdk.Tool, h func(context.Context, *call, In) (Out, error)) tool {
	need := toolTiers[t.Name]
	return tool{name: t.Name, add: func(srv *sdk.Server) {
		sdk.AddTool(srv, t, func(ctx context.Context, req *sdk.CallToolRequest, in In) (*sdk.CallToolResult, Out, error) {
			var zero Out
			tier := s.Tier()
			if !tier.Allows(need) || tier == TierOff {
				return nil, zero, denied(tier, need)
			}
			out, err := h(ctx, s.newCall(req.Session, header(req.Extra), tier), in)
			if err != nil {
				return nil, zero, err
			}
			return nil, out, nil
		})
	}}
}

func readOnly(title string) *sdk.ToolAnnotations {
	no := false
	return &sdk.ToolAnnotations{Title: title, ReadOnlyHint: true, OpenWorldHint: &no}
}

func writes(title string, destructive, idempotent bool) *sdk.ToolAnnotations {
	no := false
	return &sdk.ToolAnnotations{Title: title, DestructiveHint: &destructive, IdempotentHint: idempotent, OpenWorldHint: &no}
}
