package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/Zker67/vibe-atlas/internal/mcp"
	"github.com/Zker67/vibe-atlas/internal/sessions"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// Keys of the settings table for MCP.
const (
	keyMCPTier  = "mcpTier"
	keyMCPScope = "mcpScope"
	keyMCPToken = "mcpToken"
)

// aiChangeKeep is how long the changes AI apps made are kept.
const aiChangeKeep = 90 * 24 * time.Hour

// editingFor is how long a text the user writes in counts as being
// written in, unless the page says so again.
const editingFor = 10 * time.Minute

// mcpHost is the MCP server the app runs for AI apps (internal/mcp).
type mcpHost struct {
	mu      sync.Mutex
	svc     *mcp.Service
	host    *mcp.Host
	token   string // the token served with, "" while not serving
	problem string // why it does not serve, or ""
}

func mcpTier(db *store.Store) mcp.Tier {
	v, _, _ := db.Setting(keyMCPTier)
	if t := mcp.Tier(v); t.Valid() {
		return t
	}
	return mcp.TierOff
}

func mcpScope(db *store.Store) mcp.Scope {
	v, _, _ := db.Setting(keyMCPScope)
	if sc := mcp.Scope(v); sc.Valid() {
		return sc
	}
	return mcp.ScopeAll
}

// mcpToken returns the token of the HTTP endpoint, made the first time.
func mcpToken(db *store.Store) (string, error) {
	if v, ok, _ := db.Setting(keyMCPToken); ok && v != "" {
		return v, nil
	}
	t := mcp.NewToken()
	return t, db.SetSetting(keyMCPToken, t)
}

// startMCP makes the server, and serves it when the user has MCP on. It
// runs once the windows are made, off the way of quick capture.
func (a *app) startMCP(db *store.Store) {
	svc := mcp.NewService(mcpBackend{a.atlas}, mygo.App.Version(), mcpTier(db))
	a.mcp.mu.Lock()
	a.mcp.svc, a.mcp.host = svc, mcp.NewHost(svc, a.dataDir, mygo.App.Version())
	a.mcp.mu.Unlock()
	a.applyMCP(db)
	mygo.App.OnQuit(func() {
		a.mcp.mu.Lock()
		h := a.mcp.host
		a.mcp.mu.Unlock()
		h.Close()
	})
	go func() {
		for {
			if _, err := db.PurgeAIChangesBefore(time.Now().Add(-aiChangeKeep).UnixMilli()); err != nil {
				log.Println("purging AI changes:", err)
			}
			time.Sleep(time.Hour)
		}
	}()
}

// applyMCP serves MCP with the tier the user chose, or stops serving.
func (a *app) applyMCP(db *store.Store) {
	a.mcp.mu.Lock()
	defer a.mcp.mu.Unlock()
	if a.mcp.svc == nil {
		return // not started yet: startMCP reads the setting
	}
	tier := mcpTier(db)
	a.mcp.svc.SetScope(mcpScope(db))
	a.mcp.svc.SetTier(tier)
	if tier == mcp.TierOff {
		a.mcp.host.Stop()
		a.mcp.token, a.mcp.problem = "", ""
		return
	}
	token, err := mcpToken(db)
	if err != nil {
		a.mcp.problem = "没能保存 AI 接入的 token：" + err.Error()
		return
	}
	if a.mcp.token == token && a.mcp.host.Port() != 0 {
		return // serving already: the tools follow the tier
	}
	if _, err := a.mcp.host.Start(token); err != nil {
		a.mcp.token, a.mcp.problem = "", err.Error()
		return
	}
	a.mcp.token, a.mcp.problem = token, ""
}

// ---- What the tools read and change ----

// mcpBackend is the Atlas as the MCP tools use it (mcp.Backend): the
// methods the windows call, and a few more that are not for them.
type mcpBackend struct{ *Atlas }

func (b mcpBackend) CurrentOrgID() int64 {
	db, err := b.store()
	if err != nil {
		return store.PersonalOrg
	}
	return b.currentOrg(db)
}

func (b mcpBackend) CurrentProjectID() int64 {
	db, err := b.store()
	if err != nil {
		return 0
	}
	return b.settingID(db, keyCurrentProject)
}

func (b mcpBackend) Item(id int64) (store.Item, error) {
	db, err := b.store()
	if err != nil {
		return store.Item{}, err
	}
	return db.Item(id)
}

func (b mcpBackend) LocalPaths(text string) string {
	if b.app == nil || b.app.dataDir == "" {
		return text
	}
	return withLocalPaths(text, b.app.dataDir)
}

func (b mcpBackend) CreateItems(projectID int64, items []store.BatchItem) ([]store.Item, error) {
	return do(b.Atlas, projectID, func(db *store.Store) ([]store.Item, error) { return db.CreateItems(projectID, items) })
}

func (b mcpBackend) WriteItemNote(id int64, text string, replace bool, expected int64) (store.Item, error) {
	return b.editItem(func(db *store.Store) (store.Item, error) { return db.WriteItemNote(id, text, replace, expected) })
}

func (b mcpBackend) WriteProjectDescription(id int64, text string, replace bool, expected int64) (store.Project, error) {
	return do(b.Atlas, id, func(db *store.Store) (store.Project, error) {
		return db.WriteProjectDescription(id, text, replace, expected)
	})
}

func (b mcpBackend) SaveImageFile(path string) (string, error) {
	data, err := readImageFile(path)
	if err != nil {
		return "", err
	}
	return saveImage(b.app.dataDir, data)
}

func (b mcpBackend) Sessions(src sessions.Source) ([]sessions.Session, error) {
	a := b.Atlas
	if a.tx != nil {
		a = a.tx.parent // the reader keeps its cache on the app's Atlas
	}
	return a.sessions.List(src)
}

func (b mcpBackend) AIChanges(f store.AIChangeFilter) ([]store.AIChangeEntry, error) {
	db, err := b.store()
	if err != nil {
		return nil, err
	}
	return db.AIChanges(f)
}

func (b mcpBackend) Editing(kind string, id int64) bool { return b.isEditing(kind, id) }

// Atomic runs fn with the Atlas of one transaction (Atlas.atomic): the
// changes of a tool call and their records are kept together, or none.
func (b mcpBackend) Atomic(fn func(mcp.Backend) error) error {
	return b.atomic(func(tx *Atlas) error { return fn(mcpBackend{tx}) })
}

// errRecordOutsideTx is returned by RecordAIChange outside Atomic: a record
// is kept with its change, or not at all.
var errRecordOutsideTx = errors.New("AI 改动的记录必须和改动在同一个事务里")

// RecordAIChange keeps the change, in the transaction of the change. The
// windows learn of it with the change, once it commits: a project's mark
// shows in the lists of projects too.
func (b mcpBackend) RecordAIChange(d store.AIChangeDraft) error {
	if b.tx == nil {
		return errRecordOutsideTx
	}
	db, err := b.store()
	if err != nil {
		return err
	}
	if err := db.RecordAIChange(d); err != nil {
		return err
	}
	if d.Target == "project" {
		b.changed(0)
	}
	b.changed(d.ProjectID)
	return nil
}

var _ mcp.Backend = mcpBackend{}

// ---- Texts the user writes in ----

func editingKey(kind string, id int64) string { return kind + ":" + strconv.FormatInt(id, 10) }

func (a *Atlas) isEditing(kind string, id int64) bool {
	if a.tx != nil {
		return a.tx.parent.isEditing(kind, id) // kept in memory, not in the transaction
	}
	a.editMu.Lock()
	defer a.editMu.Unlock()
	at, ok := a.editing[editingKey(kind, id)]
	return ok && time.Since(at) < editingFor
}

// SetEditing tells the app the user writes in a text, or no longer does:
// the notes of item id (kind "note") or the description of project id
// (kind "description"). AI apps may not change it meanwhile. The page says
// so again as it saves; after ten minutes without word it counts as no
// longer.
func (a *Atlas) SetEditing(kind string, id int64, on bool) error {
	if kind != "note" && kind != "description" {
		return fmt.Errorf("未知的编辑对象：%s", kind)
	}
	a.editMu.Lock()
	defer a.editMu.Unlock()
	if a.editing == nil {
		a.editing = map[string]time.Time{}
	}
	if on {
		a.editing[editingKey(kind, id)] = time.Now()
	} else {
		delete(a.editing, editingKey(kind, id))
	}
	return nil
}

// ---- 改动记录 ----

// AIChanges lists the changes AI apps made through MCP, the last first,
// for 改动记录: all of them, those of a project, of a connection
// (session), or of one item or project (target and targetId).
func (a *Atlas) AIChanges(filter store.AIChangeFilter) ([]store.AIChangeEntry, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	list, err := db.AIChanges(filter)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Text = mcp.Describe(list[i])
	}
	return list, nil
}

// UndoAIChange undoes a change an AI app made: puts back what it changed,
// moves the items it made to the trash, brings back those it moved there.
// When what it changed was changed again since, nothing is undone and the
// conflicts are returned, unless force.
func (a *Atlas) UndoAIChange(id int64, force bool) (store.UndoResult, error) {
	return a.undoAIChanges(func(*store.Store) ([]int64, error) { return []int64{id}, nil }, force)
}

// UndoAISession undoes the changes an AI app made in one connection
// (session) not undone yet, the last first, all at once, as UndoAIChange.
func (a *Atlas) UndoAISession(session string, force bool) (store.UndoResult, error) {
	return a.undoAIChanges(func(db *store.Store) ([]int64, error) { return db.SessionChanges(session) }, force)
}

func (a *Atlas) undoAIChanges(ids func(*store.Store) ([]int64, error), force bool) (store.UndoResult, error) {
	db, err := a.store()
	if err != nil {
		return store.UndoResult{}, err
	}
	list, err := ids(db)
	if err != nil {
		return store.UndoResult{}, err
	}
	res, err := db.UndoAIChanges(list, force)
	if err != nil {
		return store.UndoResult{}, err
	}
	if len(res.Undone) > 0 {
		a.changed(0) // projects too: their descriptions, stages, names
		a.changedAll(res.Projects)
	}
	return res, nil
}

// ---- Settings → AI 接入 ----

// MCPStatus is how the MCP server is doing, for 设置 → AI 接入.
type MCPStatus struct {
	Tier mcp.Tier `json:"tier"`
	// Port is the port served on, or 0 while not serving.
	Port int `json:"port"`
	// Clients are the AI apps connected now.
	Clients  []mcp.Client `json:"clients"`
	LastCall mcp.Client   `json:"lastCall"`
	// Problem says why it does not serve, or "".
	Problem string `json:"problem"`
	// Program is the path of the app's program, which AI apps start with
	// the argument mcp.
	Program string `json:"program"`
	// Dev is set in development builds: their data is apart from the
	// installed app's.
	Dev bool `json:"dev"`
	// RecentChanges counts the changes AI apps made in the last 24 hours.
	RecentChanges int `json:"recentChanges"`
}

// MCPStatus tells how the MCP server is doing.
func (a *Atlas) MCPStatus() (MCPStatus, error) {
	db, err := a.store()
	if err != nil {
		return MCPStatus{}, err
	}
	s := MCPStatus{Tier: mcpTier(db), Clients: []mcp.Client{}, Dev: mygo.IsDev()}
	s.Program, _ = os.Executable()
	s.RecentChanges, _ = db.AIChangeCount(time.Now().Add(-24 * time.Hour).UnixMilli())
	if a.app != nil {
		a.app.mcp.mu.Lock()
		if a.app.mcp.host != nil {
			s.Port = a.app.mcp.host.Port()
			s.Problem = a.app.mcp.problem
		}
		svc := a.app.mcp.svc
		a.app.mcp.mu.Unlock()
		if svc != nil && s.Port != 0 {
			s.Clients = svc.Clients()
			s.LastCall = svc.LastCall()
		}
	}
	return s, nil
}

// SetMCPTier sets how far AI apps may go: off (out of the box), read,
// edit or full. Off, the app serves no MCP.
func (a *Atlas) SetMCPTier(tier mcp.Tier) (Settings, error) {
	db, err := a.store()
	if err != nil {
		return Settings{}, err
	}
	if !tier.Valid() {
		return Settings{}, fmt.Errorf("未知的权限：%s", tier)
	}
	if err := db.SetSetting(keyMCPTier, string(tier)); err != nil {
		return Settings{}, err
	}
	if a.app != nil {
		a.app.applyMCP(db)
	}
	a.settingsChanged()
	return a.Settings()
}

// SetMCPScope sets which projects AI apps may change: all (out of the
// box), or folder, the project of the folder the AI app works in and the
// chores of its organization. It holds from their next call on.
func (a *Atlas) SetMCPScope(scope mcp.Scope) (Settings, error) {
	db, err := a.store()
	if err != nil {
		return Settings{}, err
	}
	if !scope.Valid() {
		return Settings{}, fmt.Errorf("未知的写入范围：%s", scope)
	}
	if err := db.SetSetting(keyMCPScope, string(scope)); err != nil {
		return Settings{}, err
	}
	if a.app != nil {
		a.app.applyMCP(db)
	}
	a.settingsChanged()
	return a.Settings()
}

// The AI apps MCPSetup writes the setup for.
const (
	SetupClaudeCode = "claude-code"
	SetupCodex      = "codex"
	SetupJSON       = "json"
	SetupHTTP       = "http"
)

// MCPSetup writes how to connect an AI app: the command for Claude Code
// or Codex, the JSON most other apps take, or, for http, the endpoint with
// its token.
func (a *Atlas) MCPSetup(client string) (string, error) {
	db, err := a.store()
	if err != nil {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	switch client {
	case SetupClaudeCode:
		return fmt.Sprintf(`claude mcp add --scope user --transport stdio vibe-atlas -- "%s" mcp`, exe), nil
	case SetupCodex:
		return fmt.Sprintf(`codex mcp add vibe-atlas -- "%s" mcp`, exe), nil
	case SetupJSON:
		b, err := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{
			"vibe-atlas": map[string]any{"command": exe, "args": []string{"mcp"}}}}, "", "  ")
		return string(b), err
	case SetupHTTP:
		token, err := mcpToken(db)
		if err != nil {
			return "", err
		}
		port := mcp.DefaultPort
		if a.app != nil {
			a.app.mcp.mu.Lock()
			if a.app.mcp.host != nil && a.app.mcp.host.Port() != 0 {
				port = a.app.mcp.host.Port()
			}
			a.app.mcp.mu.Unlock()
		}
		return fmt.Sprintf("地址：http://127.0.0.1:%d/mcp\n请求头：Authorization: Bearer %s\n\nClaude Code：\nclaude mcp add --scope user --transport http vibe-atlas http://127.0.0.1:%d/mcp --header \"Authorization: Bearer %s\"",
			port, token, port, token), nil
	}
	return "", fmt.Errorf("未知的客户端：%s", client)
}

// RegenerateMCPToken makes a new token for the HTTP endpoint: what used
// the old one must be set up again. The stdio bridge reads it by itself:
// the app refuses the old token, and the bridge, reading mcp.json again,
// carries on with the new one, its conversation open.
func (a *Atlas) RegenerateMCPToken() error {
	db, err := a.store()
	if err != nil {
		return err
	}
	if err := db.SetSetting(keyMCPToken, mcp.NewToken()); err != nil {
		return err
	}
	if a.app != nil {
		a.app.applyMCP(db)
	}
	return nil
}

// ---- The bridge ----

// runBridge is `vibe-atlas mcp`: it connects the AI app that started it,
// on stdio, to the running app, starting it in the tray when needed.
func runBridge() int {
	dir, err := dataDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vibe-atlas mcp:", err)
		return 1
	}
	exe, _ := os.Executable()
	b := &mcp.Bridge{DataDir: dir, Exe: exe, Headers: mcp.AgentHeaders()}
	if err := b.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "vibe-atlas mcp:", err)
		return 1
	}
	return 0
}

// startedInBackground tells whether the app was started to wait in the
// tray, by the bridge.
func startedInBackground(args []string) bool {
	return slices.Contains(args, mcp.BackgroundArg)
}
