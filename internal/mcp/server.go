package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/sessions"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// Service is the MCP server of the running app: its tools, which follow
// the tier, its guide and the AI apps connected to it.
type Service struct {
	b        Backend
	server   *sdk.Server
	mu       sync.Mutex
	tier     Tier
	scope    Scope
	clients  map[*sdk.ServerSession]Client
	lastCall Client
	tools    []tool
	// down is why the app cannot be reached, in the stand-in the bridge
	// serves meanwhile (NewStandIn); nil in the app.
	down error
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
	// HeaderBridge names the bridge process: the changes made through it
	// are one group in 改动记录 however often it connects again.
	HeaderBridge = "X-Vibe-Atlas-Bridge"
)

// tool is a tool to register while the tier allows it.
type tool struct {
	name string
	add  func(*sdk.Server)
}

// call is what a tool handler gets besides its input.
type call struct {
	s *Service
	// b is what the call reads and changes: the Service's Backend, or,
	// within atomic, the Backend of its transaction.
	b       Backend
	client  string
	session string
	tier    Tier
	scope   Scope
	// agentSession is the link to the AI app's conversation, and cwd the
	// folder it works in, when the bridge told them; else "".
	agentSession, cwd string
}

// atomic runs fn with a call whose every read and change is one
// transaction (Backend.Atomic): kept when fn returns nil, none of it when
// it fails. fn does the database's work only: no files, no waiting.
func (c *call) atomic(fn func(tx *call) error) error {
	return c.b.Atomic(func(b Backend) error {
		tx := *c
		tx.b = b
		return fn(&tx)
	})
}

// mayWrite fails unless the scope lets this call change each of the
// projects ids. With the scope folder, it may change the project of the
// folder the bridge was started in, and the chores of that project's
// organization: the bridge's folder, not the cwd the AI app gives
// get_context, which the AI writes itself.
func (c *call) mayWrite(w *world, ids ...int64) error {
	if c.scope != ScopeFolder {
		return nil
	}
	var home *store.Project
	if c.cwd != "" {
		if p, ok := w.projectAt(c.cwd); ok {
			home = &p
		}
	}
	for _, id := range ids {
		target := w.byID[id]
		if home != nil && (id == home.ID || target.Kind == store.KindChores && target.OrgID == home.OrgID) {
			continue
		}
		return outOfScope(home, target)
	}
	return nil
}

// capabilities are what the server tells AI apps it has. Tools and prompts
// come and go with the tier, and the stand-in has the same: the apps are
// told of changes.
func capabilities() *sdk.ServerCapabilities {
	return &sdk.ServerCapabilities{
		Tools:     &sdk.ToolCapabilities{ListChanged: true},
		Prompts:   &sdk.PromptCapabilities{ListChanged: true},
		Resources: &sdk.ResourceCapabilities{ListChanged: true},
	}
}

func newService(b Backend, version string) *Service {
	s := &Service{b: b, scope: ScopeAll, clients: map[*sdk.ServerSession]Client{}}
	s.server = sdk.NewServer(&sdk.Implementation{Name: "vibe-atlas", Title: "Vibe Atlas", Version: version}, &sdk.ServerOptions{
		Instructions:       Instructions,
		InitializedHandler: func(_ context.Context, req *sdk.InitializedRequest) { s.clientOf(req.Session) },
		Capabilities:       capabilities(),
	})
	s.addGuide()
	s.tools = append(readTools(s), writeTools(s)...)
	return s
}

// NewService makes the server, with the tools tier allows. version is the
// app's.
func NewService(b Backend, version string, tier Tier) *Service {
	s := newService(b, version)
	s.SetTier(tier)
	return s
}

// NewStandIn makes the server the bridge serves while it cannot reach the
// app, with the same instructions, tools, prompts and guide as the app's
// at the full tier, so that the AI app sees no change once the bridge
// reaches it: the tools and prompts answer why, the guide is there.
func NewStandIn(version string, why error) *Service {
	s := newService(nil, version)
	s.down = why
	s.SetTier(TierFull)
	return s
}

// SetDown changes why the stand-in cannot reach the app.
func (s *Service) SetDown(why error) {
	s.mu.Lock()
	s.down = why
	s.mu.Unlock()
}

func (s *Service) unavailable() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.down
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
	// A CLI command is a single request. Keeping one entry per command
	// until the next time Settings opens would retain closed sessions.
	if isCLI(c.Name) {
		return c
	}
	s.clients[ss] = c
	return c
}

func newSessionID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// maxHeader is how long a header the bridge sets may be.
const maxHeader = 4096

// newCall is what a handler gets for a request on ss with header h. The
// changes it makes are grouped by the bridge that sent it, else by the
// connection: an app connected over HTTP itself.
func (s *Service) newCall(ss *sdk.ServerSession, h http.Header, tier Tier) *call {
	cl := s.clientOf(ss)
	s.mu.Lock()
	s.lastCall = Client{Name: cl.Name, Since: time.Now().UnixMilli()}
	s.mu.Unlock()
	c := &call{s: s, b: s.b, tier: tier, scope: s.Scope(), client: cl.Name, session: cl.session}
	if h == nil {
		return c
	}
	if id := h.Get(HeaderBridge); validBridgeID(id) {
		c.session = id
	}
	if link := h.Get(HeaderAgentSession); len(link) <= maxHeader {
		if _, _, ok := sessions.Parse(link); ok {
			c.agentSession = link
		}
	}
	if raw := h.Get(HeaderCwd); len(raw) <= maxHeader {
		if cwd, err := url.PathUnescape(raw); err == nil {
			c.cwd = cwd
		}
	}
	return c
}

// LastCall includes clients that disconnected immediately after the call.
func (s *Service) LastCall() Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastCall
}

// validBridgeID tells whether id is one newSessionID could have made.
func validBridgeID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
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

// Scope is which projects AI apps may change now.
func (s *Service) Scope() Scope {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scope
}

// SetScope lets AI apps change the projects sc allows, from their next
// call on.
func (s *Service) SetScope(sc Scope) {
	if !sc.Valid() {
		sc = ScopeAll
	}
	s.mu.Lock()
	s.scope = sc
	s.mu.Unlock()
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
// when called, and gets the name of the calling app. Its input schema is
// made from In, with the values of the parameters in enums.
func addTool[In, Out any](s *Service, t *sdk.Tool, h func(context.Context, *call, In) (Out, error)) tool {
	need := toolTiers[t.Name]
	schema, err := jsonschema.For[In](&jsonschema.ForOptions{})
	if err == nil {
		err = addEnums(schema, enums[t.Name])
	}
	if err != nil {
		panic(fmt.Sprintf("tool %s: %v", t.Name, err))
	}
	t.InputSchema = schema
	return tool{name: t.Name, add: func(srv *sdk.Server) {
		sdk.AddTool(srv, t, func(ctx context.Context, req *sdk.CallToolRequest, in In) (*sdk.CallToolResult, Out, error) {
			var zero Out
			if why := s.unavailable(); why != nil && t.Name != "get_guide" {
				return nil, zero, why
			}
			tier := s.Tier()
			if !tier.Allows(need) || tier == TierOff {
				return nil, zero, denied(tier, need)
			}
			out, err := h(ctx, s.newCall(req.Session, header(req.Extra), tier), in)
			if err != nil {
				// Keep the existing text for MCP clients and provide a machine
				// readable copy for the CLI, independent of locale and wording.
				var detail *codedError
				if errors.As(err, &detail) {
					res := &sdk.CallToolResult{Meta: sdk.Meta{ErrorMeta: detail}}
					res.SetError(err)
					return res, zero, nil
				}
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

// The values of the parameters that take one of a few, from the store's
// constants: the one list of them. Each tool's are keyed by the path of
// the parameter: name, name[] for the items of a list, and list[].name for
// a field of them.
var (
	statusValues = []string{string(store.StatusTodo), string(store.StatusScheduled), string(store.StatusDoing), string(store.StatusDone)}
	typeValues   = []string{string(store.TypeImprove), string(store.TypeBug), string(store.TypeFeature)}
	stageValues  = []string{string(store.StagePlanning), string(store.StageDeveloping), string(store.StageTesting),
		string(store.StageLive), string(store.StagePaused), string(store.StageFinished)}
	modeValues  = []string{"append", "replace"}
	placeValues = []string{string(store.PlaceBefore), string(store.PlaceAfter), string(store.PlaceInside)}

	enums = map[string]map[string][]string{
		"list_projects":   {"stage": stageValues},
		"list_items":      {"status[]": statusValues, "type[]": typeValues},
		"create_items":    {"items[].type": typeValues, "items[].status": statusValues},
		"update_item":     {"type": typeValues, "noteMode": modeValues},
		"set_item_status": {"status": append(slices.Clone(statusValues), statusReopen)},
		"update_project":  {"stage": stageValues, "descriptionMode": modeValues},
		"move_items":      {"place": placeValues},
		"get_guide":       {"topic": append(guideTopicNames(), topicAll)},
	}
)

// statusReopen is the status set_item_status takes back to the one before
// done.
const statusReopen = "reopen"

// EnumValues returns the same choices used by the tool schema, so CLI
// usage errors can refer to the option the user passed.
func EnumValues(method, path string) []string {
	return slices.Clone(enums[method][path])
}

// addEnums gives the parameters of schema at the paths of values their
// values. A parameter that may be null keeps it.
func addEnums(schema *jsonschema.Schema, values map[string][]string) error {
	for path, list := range values {
		p := schema
		for _, part := range splitPath(path) {
			if part == "[]" {
				if p.Items == nil {
					return fmt.Errorf("%s: not a list", path)
				}
				p = p.Items
				continue
			}
			next, ok := p.Properties[part]
			if !ok {
				return fmt.Errorf("%s: no parameter %s", path, part)
			}
			p = next
		}
		p.Enum = make([]any, 0, len(list)+1)
		for _, v := range list {
			p.Enum = append(p.Enum, v)
		}
		if slices.Contains(p.Types, "null") {
			p.Enum = append(p.Enum, nil)
		}
	}
	return nil
}

// splitPath splits items[].type into items, [], type.
func splitPath(path string) []string {
	var out []string
	cur := ""
	for i := 0; i < len(path); i++ {
		switch {
		case path[i] == '[' && i+1 < len(path) && path[i+1] == ']':
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			out = append(out, "[]")
			i++
		case path[i] == '.':
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
		default:
			cur += string(path[i])
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
