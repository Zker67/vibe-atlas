package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/Zker67/vibe-atlas/internal/mcp"
	"github.com/Zker67/vibe-atlas/internal/sessions"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// Atlas is what the pages of Vibe Atlas call: the projects, modules and
// items kept on this machine, and the parts of the desktop the app uses.
// Errors carry messages written for the user, which the pages show as they
// are.
type Atlas struct {
	app *app

	mu sync.RWMutex
	db *store.Store

	sessions sessions.Reader

	// lastMerge is how to take back the last merge, which UnmergeItems
	// undoes; nil when there is none.
	mergeMu   sync.Mutex
	lastMerge *store.Unmerge

	// editing is when the user last said they write in a text, by
	// editingKey; AI apps may not change it meanwhile (mcp_host.go).
	editMu  sync.Mutex
	editing map[string]time.Time

	// tx is set on an Atlas atomic made: what to do once its transaction
	// commits. nil on the app's own.
	tx *atlasTx
}

// atlasTx is what an Atlas made by atomic does once its transaction
// commits, instead of right away: tell the windows about the projects that
// changed, dismiss the notifications of items and wake the scheduler. The
// windows would fetch the data before it is there, and a rollback undoes
// what they were to learn of.
type atlasTx struct {
	// parent is the Atlas atomic was called on.
	parent   *Atlas
	projects []int64 // changed, 0 for the list of projects
	dismiss  []int64
	wake     bool
}

// atomic runs fn with an Atlas whose every change is in one transaction:
// kept when fn returns nil, none of it when fn fails. The windows learn of
// the changes once they are kept, each project once. fn may only do the
// database's work: the app's other calls wait until it returns.
func (a *Atlas) atomic(fn func(tx *Atlas) error) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	pending := &atlasTx{parent: a}
	if err := db.Atomic(func(sdb *store.Store) error {
		return fn(&Atlas{app: a.app, db: sdb, tx: pending})
	}); err != nil {
		return err
	}
	a.changedAll(pending.projects)
	if len(pending.dismiss) > 0 {
		a.dismissNotifications(pending.dismiss...)
	}
	if pending.wake {
		a.wakeScheduler()
	}
	return nil
}

// Changed is broadcast to every window after projects, modules or items
// change, in any window: pages fetch what they show again.
var Changed = mygo.NewEvent[Change]("changed")

// Change tells what changed.
type Change struct {
	// ProjectID is the project whose modules or items changed, or 0 when
	// the list of projects changed.
	ProjectID int64 `json:"projectId"`
}

// SettingsChanged is broadcast to every window after the settings change.
var SettingsChanged = mygo.NewEvent[Settings]("settingsChanged")

// CaptureShown is sent to the quick capture panel each time it shows.
var CaptureShown = mygo.NewEvent[CaptureState]("captureShown")

// ItemsDue is broadcast to every window when one or more scheduled items
// reach their scheduled time.
var ItemsDue = mygo.NewEvent[[]store.DueItem]("itemsDue")

// FocusTarget tells the main window what to navigate to when the user clicks
// a desktop notification.
type FocusTarget struct {
	OrgID          int64 `json:"orgId"`
	ProjectID      int64 `json:"projectId"`
	ItemID         int64 `json:"itemId"`
	BoardScheduled bool  `json:"boardScheduled"`
}

// FocusDue is sent to the main window when the user clicks a scheduled item
// desktop notification.
var FocusDue = mygo.NewEvent[FocusTarget]("focusDue")

// CaptureState is how the quick capture panel starts.
type CaptureState struct {
	// OrgID is the organization open in the main window, whose projects
	// the panel lists.
	OrgID int64 `json:"orgId"`
	// ProjectID is the project of OrgID new items go to unless the user
	// picks another: the one open in the main window, else the one last
	// captured into, else the first; 0 when the organization has no
	// project.
	ProjectID int64 `json:"projectId"`
	// ModuleID is the module of ProjectID new items go to, 0 for none.
	ModuleID int64 `json:"moduleId"`
	// Status is the status new items start in: todo, unless the panel was
	// opened from a section of the queue.
	Status store.ItemStatus `json:"status"`
	// Asked is true when the main window opened the panel for this place,
	// with the + of a section: it then wins over the place a draft was
	// written for.
	Asked bool `json:"asked"`
}

// Theme is the appearance the user chose.
type Theme string

// The appearances.
const (
	ThemeSystem Theme = "system" // 跟随系统
	ThemeLight  Theme = "light"  // 亮色
	ThemeDark   Theme = "dark"   // 暗色
)

// Settings are the user's preferences.
type Settings struct {
	// Shortcut is the global shortcut of quick capture, such as
	// "Ctrl+Alt+Space".
	Shortcut string `json:"shortcut"`
	// DefaultShortcut is the shortcut quick capture has out of the box.
	DefaultShortcut string `json:"defaultShortcut"`
	// ShortcutError says why Shortcut does not work, or "".
	ShortcutError string `json:"shortcutError"`
	// BossKey is the global shortcut that hides every window at once and
	// brings the main window back, or "" while not set (out of the box).
	BossKey string `json:"bossKey"`
	// BossKeyError says why BossKey does not work, or "".
	BossKeyError string `json:"bossKeyError"`
	Theme        Theme  `json:"theme"`
	// Wallpaper is the picture behind the main window; while it shows, the
	// frame and panel are frosted glass. Quick capture never shows it.
	Wallpaper Wallpaper `json:"wallpaper"`
	// Glass is the frosted glass of the frame and panel.
	Glass Glass `json:"glass"`
	// WindowOpacity is the opacity of the whole main window, 40 to 100 %.
	WindowOpacity int `json:"windowOpacity"`
	// ShareLinks lets a sub-item without a link of its own open the link of
	// the nearest item above it that has one. On by default.
	ShareLinks bool `json:"shareLinks"`
	// SessionSource is where the sessions to link items to are read from:
	// Claude Code, Codex or codeg, one of them; "" (out of the box) for
	// none.
	SessionSource sessions.Source `json:"sessionSource"`
	// AttachMode is how files pasted or dropped in a note are taken: kept
	// in the app (out of the box; larger than 20 MB and folders are
	// referred to where they are), or referred to where they are.
	AttachMode AttachMode `json:"attachMode"`
	// TrashDays is how many days items stay in the trash before they are
	// deleted for good, or 0 to keep them until the user empties it. 30 out
	// of the box.
	TrashDays int `json:"trashDays"`
	// UpdateCheck is when the app checks for a newer version by itself:
	// off, at launch (out of the box), or at launch and then every
	// UpdateInterval hours.
	UpdateCheck UpdateCheck `json:"updateCheck"`
	// UpdateInterval is the hours between checks with UpdateCheckInterval:
	// 1, 6 or 24 (out of the box).
	UpdateInterval int `json:"updateInterval"`
	// OpenAtLogin starts the app in the tray when the user logs in. It is
	// read from the system each time, so that turning it off there (Task
	// Manager on Windows) shows here too. Off out of the box.
	OpenAtLogin bool `json:"openAtLogin"`
	// CanOpenAtLogin is false in development builds: the system would start
	// the temporary build.
	CanOpenAtLogin bool `json:"canOpenAtLogin"`
	// LookDefaults are the looks the app has out of the box.
	LookDefaults LookDefaults `json:"lookDefaults"`
	// DataDir is the folder of the database.
	DataDir string `json:"dataDir"`
	// CurrentProjectID is the project open in the main window, or 0.
	CurrentProjectID int64 `json:"currentProjectId"`
	// CurrentOrgID is the organization open in the main window: 个人 until
	// the user switches.
	CurrentOrgID int64 `json:"currentOrgId"`
	// MCPTier is how far AI apps may go through MCP: off (out of the
	// box), read, edit or full.
	MCPTier mcp.Tier `json:"mcpTier"`
	// MCPScope is which projects AI apps may change: all (out of the box),
	// or folder, the project of the folder the AI app works in and the
	// chores of its organization. A guard against going to the wrong
	// project, not a boundary.
	MCPScope mcp.Scope `json:"mcpScope"`
}

// Keys of the settings table.
const (
	keyShortcut       = "shortcut"
	keyBossKey        = "bossKey"
	keyTheme          = "theme"
	keyShareLinks     = "shareLinks"
	keyTrashDays      = "trashDays"
	keySessionSource  = "sessionSource"
	keyCurrentProject = "currentProject"
	keyCurrentOrg     = "currentOrg"
	keyLastCapture    = "lastCaptureProject"
	keyUpdateCheck    = "updateCheck"
	keyUpdateInterval = "updateInterval"
)

var errStarting = errors.New("Vibe Atlas 还在启动，请稍候再试")

func (a *Atlas) store() (*store.Store, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.db == nil {
		return nil, errStarting
	}
	return a.db, nil
}

func (a *Atlas) setStore(db *store.Store) {
	a.mu.Lock()
	a.db = db
	a.mu.Unlock()
	// A merge in another database is not one to take back here.
	a.mergeMu.Lock()
	a.lastMerge = nil
	a.mergeMu.Unlock()
}

// changed tells every window that a project's modules or items changed,
// or the list of projects when projectID is 0.
func (a *Atlas) changed(projectID int64) {
	if a.tx != nil {
		a.tx.projects = append(a.tx.projects, projectID)
		return
	}
	broadcastChanged(Change{ProjectID: projectID})
}

// broadcastChanged sends Changed to every window; tests watch it.
var broadcastChanged = func(c Change) { _ = Changed.Broadcast(c) }

// do runs fn with the store, then tells the windows about the change to
// projectID when fn succeeded.
func do[T any](a *Atlas, projectID int64, fn func(*store.Store) (T, error)) (T, error) {
	db, err := a.store()
	if err != nil {
		var zero T
		return zero, err
	}
	v, err := fn(db)
	if err == nil {
		a.changed(projectID)
	}
	return v, err
}

// ---- Projects ----

// Projects returns every project, in the user's order, then the chores
// (杂务, kind chores) of each organization.
func (a *Atlas) Projects() ([]store.Project, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.Projects()
}

// CreateProject adds a project at the end of the list, in the
// organization open in the main window.
func (a *Atlas) CreateProject(name string) (store.Project, error) {
	return do(a, 0, func(db *store.Store) (store.Project, error) {
		return db.AddProject(store.ProjectDraft{Name: name, OrgID: a.currentOrg(db)}, "")
	})
}

// RenameProject renames a project.
func (a *Atlas) RenameProject(id int64, name string) (store.Project, error) {
	return do(a, 0, func(db *store.Store) (store.Project, error) { return db.RenameProject(id, name) })
}

// SetProjectDescription replaces a project's notes, in Markdown.
func (a *Atlas) SetProjectDescription(id int64, description string) (store.Project, error) {
	return do(a, id, func(db *store.Store) (store.Project, error) { return db.SetProjectDescription(id, description) })
}

// SetProjectStage moves a project to another stage: planning (立项中),
// developing (开发中), testing (测试中), live (上线中), paused (搁置中) or
// finished (完结). The chores have no stage.
func (a *Atlas) SetProjectStage(id int64, stage store.ProjectStage) (store.Project, error) {
	return do(a, 0, func(db *store.Store) (store.Project, error) { return db.SetProjectStage(id, stage) })
}

// ProjectActivity returns how much each project of an organization has
// moved lately, for 全部项目: when it last changed, and when each of its
// items done since since (Unix milliseconds) was done. The chores come
// last.
func (a *Atlas) ProjectActivity(orgID, since int64) ([]store.ProjectActivity, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.ProjectActivity(orgID, since)
}

// OrgItems returns the items of every project of an organization, for
// 全部项目: doing, then to do, then done, without their notes.
func (a *Atlas) OrgItems(orgID int64) ([]store.Item, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.OrgItems(orgID)
}

// AllItems returns the items of every project of every organization, for
// the search: doing, then to do, then done, without their notes.
func (a *Atlas) AllItems() ([]store.Item, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.AllItems()
}

// SearchNotes returns the items, of every project, whose note has every
// word of the query, the latest changed first, at most 30, each with the
// stretch of its note around the first word.
func (a *Atlas) SearchNotes(query string) ([]store.NoteHit, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.SearchNotes(query)
}

// ChooseProjectFolder asks for a folder and binds the project to it, with
// the project's own icon found there. It returns the project unchanged
// when the user cancels. The chores take no folder.
func (a *Atlas) ChooseProjectFolder(ctx context.Context, id int64) (store.Project, error) {
	db, err := a.store()
	if err != nil {
		return store.Project{}, err
	}
	p, err := db.Project(id)
	if err != nil {
		return p, err
	}
	if p.Kind == store.KindChores {
		return p, errors.New("杂务不能绑定文件夹")
	}
	opts := mygo.OpenDialogOptions{
		Parent:      mygo.CallerWindow(ctx),
		Title:       "选择「" + p.Name + "」的项目文件夹",
		ButtonLabel: "选择",
		Directory:   true,
	}
	if p.FolderExists {
		opts.DefaultPath = p.FolderPath
	}
	paths, err := mygo.Dialog.Open(opts)
	if err != nil {
		return p, fmt.Errorf("打不开选择文件夹的窗口：%w", err)
	}
	if len(paths) == 0 {
		return p, nil
	}
	icon := detectProjectIcon(a.app.dataDir, paths[0])
	return do(a, 0, func(db *store.Store) (store.Project, error) {
		if _, err := db.SetProjectFolder(id, paths[0]); err != nil {
			return store.Project{}, err
		}
		return db.SetProjectDetectedIcon(id, icon)
	})
}

// ClearProjectFolder unbinds a project from its folder.
func (a *Atlas) ClearProjectFolder(id int64) (store.Project, error) {
	return do(a, 0, func(db *store.Store) (store.Project, error) { return db.SetProjectFolder(id, "") })
}

// OpenProjectFolder opens the project's folder in the file manager.
func (a *Atlas) OpenProjectFolder(id int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	folder, err := projectFolder(db, id)
	if err != nil {
		return err
	}
	if err := mygo.Shell.OpenPath(folder); err != nil {
		return fmt.Errorf("打不开文件夹：%w", err)
	}
	return nil
}

// NewSessionInFolder opens a new session of the session source the user
// set, working in the project's folder and waiting for the first prompt:
// in Claude Desktop for Claude Code, in the Codex app for Codex. codeg has
// no link for it.
func (a *Atlas) NewSessionInFolder(id int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	link, err := newSessionLink(db, id)
	if err != nil {
		return err
	}
	if err := mygo.Shell.OpenExternal(link); err != nil {
		return fmt.Errorf("打不开新会话，可能没有安装对应的桌面版：%w", err)
	}
	return nil
}

// newSessionLink is the link NewSessionInFolder opens for project id.
func newSessionLink(db *store.Store, id int64) (string, error) {
	folder, err := projectFolder(db, id)
	if err != nil {
		return "", err
	}
	src := sessionSource(db)
	switch src {
	case sessions.None:
		return "", errors.New("还没有选择会话来源：设置 → 改进点 → 会话来源")
	case sessions.Codeg:
		return "", errors.New("codeg 没有提供在某个文件夹新建会话的链接")
	}
	return sessions.NewSessionLink(src, folder), nil
}

// projectFolder is the folder project id is bound to, which must exist.
func projectFolder(db *store.Store, id int64) (string, error) {
	p, err := db.Project(id)
	if err != nil {
		return "", err
	}
	if p.FolderPath == "" {
		return "", errors.New("这个项目还没有绑定文件夹")
	}
	if !p.FolderExists {
		return "", fmt.Errorf("文件夹不存在：%s", p.FolderPath)
	}
	return p.FolderPath, nil
}

// DeleteProject deletes a project with its modules and items. The chores
// cannot be deleted.
func (a *Atlas) DeleteProject(id int64) error {
	_, err := do(a, 0, func(db *store.Store) (struct{}, error) { return struct{}{}, db.DeleteProject(id) })
	return err
}

// ReorderProjects puts the projects in the order of ids.
func (a *Atlas) ReorderProjects(ids []int64) error {
	_, err := do(a, 0, func(db *store.Store) (struct{}, error) { return struct{}{}, db.ReorderProjects(ids) })
	return err
}

// ---- Organizations ----

// Orgs returns every organization: 个人 first, then the others in the order
// they were added.
func (a *Atlas) Orgs() ([]store.Org, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.Orgs()
}

// CreateOrg adds an organization, with its chores.
func (a *Atlas) CreateOrg(draft store.OrgDraft) (store.Org, error) {
	return do(a, 0, func(db *store.Store) (store.Org, error) { return db.CreateOrg(draft) })
}

// EditOrg replaces an organization's name and icon.
func (a *Atlas) EditOrg(id int64, draft store.OrgDraft) (store.Org, error) {
	return do(a, 0, func(db *store.Store) (store.Org, error) { return db.EditOrg(id, draft) })
}

// DeleteOrg deletes an organization other than 个人; its projects move to
// 个人, and what its chores hold joins the chores of 个人. It returns how
// many projects moved.
func (a *Atlas) DeleteOrg(id int64) (int, error) {
	return do(a, 0, func(db *store.Store) (int, error) { return db.DeleteOrg(id) })
}

// SetProjectOrg moves a project to another organization, at the end of its
// projects. The chores stay in theirs.
func (a *Atlas) SetProjectOrg(id, orgID int64) (store.Project, error) {
	return do(a, 0, func(db *store.Store) (store.Project, error) { return db.SetProjectOrg(id, orgID) })
}

// ---- Modules ----

// Modules returns the modules of a project, in the user's order.
func (a *Atlas) Modules(projectID int64) ([]store.Module, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.Modules(projectID)
}

// CreateModule adds a module at the end of the project's.
func (a *Atlas) CreateModule(projectID int64, name string) (store.Module, error) {
	return do(a, projectID, func(db *store.Store) (store.Module, error) { return db.CreateModule(projectID, name) })
}

// RenameModule renames a module.
func (a *Atlas) RenameModule(id int64, name string) (store.Module, error) {
	return do(a, 0, func(db *store.Store) (store.Module, error) { return db.RenameModule(id, name) })
}

// DeleteModule deletes a module; its items stay in the project, without a
// module. It returns how many there were.
func (a *Atlas) DeleteModule(id int64) (int, error) {
	return do(a, 0, func(db *store.Store) (int, error) { return db.DeleteModule(id) })
}

// ReorderModules puts the modules of a project in the order of ids.
func (a *Atlas) ReorderModules(projectID int64, ids []int64) error {
	_, err := do(a, projectID, func(db *store.Store) (struct{}, error) { return struct{}{}, db.ReorderModules(projectID, ids) })
	return err
}

// ---- Items ----

// Items returns the items of a project: doing, to do in the user's order,
// then done, the most recently done first.
func (a *Atlas) Items(projectID int64) ([]store.Item, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.Items(projectID)
}

// CreateItem adds an item to do at the end of the project's list.
func (a *Atlas) CreateItem(item store.NewItem) (store.Item, error) {
	return do(a, item.ProjectID, func(db *store.Store) (store.Item, error) { return db.CreateItem(item) })
}

// SetItemTitle changes the title of an item.
func (a *Atlas) SetItemTitle(id int64, title string) (store.Item, error) {
	return a.editItem(func(db *store.Store) (store.Item, error) { return db.SetItemTitle(id, title) })
}

// SetItemType changes the kind of an item.
func (a *Atlas) SetItemType(id int64, itemType store.ItemType) (store.Item, error) {
	return a.editItem(func(db *store.Store) (store.Item, error) { return db.SetItemType(id, itemType) })
}

// SetItemModule puts an item in a module of its project, or in none when
// moduleID is 0.
func (a *Atlas) SetItemModule(id, moduleID int64) (store.Item, error) {
	return a.editItem(func(db *store.Store) (store.Item, error) { return db.SetItemModule(id, moduleID) })
}

// SetItemNote replaces the notes of an item, in Markdown.
func (a *Atlas) SetItemNote(id int64, note string) (store.Item, error) {
	return a.editItem(func(db *store.Store) (store.Item, error) { return db.SetItemNote(id, note) })
}

// SetItemDeeplink binds an item to a link, or unbinds it when link is
// blank. A local path becomes a file: link.
func (a *Atlas) SetItemDeeplink(id int64, link string) (store.Item, error) {
	return a.editItem(func(db *store.Store) (store.Item, error) { return db.SetItemDeeplink(id, link) })
}

// SetItemStatus moves an item to to do, doing, scheduled or done. A
// recurring item is never done: done, it finishes its round and comes back
// scheduled for the next one.
func (a *Atlas) SetItemStatus(id int64, status store.ItemStatus) (store.Item, error) {
	it, err := a.editItem(func(db *store.Store) (store.Item, error) { return db.SetItemStatus(id, status) })
	if err == nil && status != store.StatusScheduled {
		a.dismissNotifications(id)
	}
	if err == nil && status == store.StatusDone && it.Status == store.StatusScheduled {
		a.wakeScheduler()
	}
	return it, err
}

// ScheduleItem sets an item's status to scheduled for at (Unix milliseconds).
func (a *Atlas) ScheduleItem(id, at int64) (store.Item, error) {
	it, err := a.editItem(func(db *store.Store) (store.Item, error) { return db.ScheduleItem(id, at) })
	if err == nil {
		a.dismissNotifications(id)
		a.wakeScheduler()
	}
	return it, err
}

// ScheduleItems sets each item in ids to scheduled for at (Unix milliseconds).
func (a *Atlas) ScheduleItems(ids []int64, at int64) ([]store.Item, error) {
	items, err := a.editItems(func(db *store.Store) ([]store.Item, error) { return db.ScheduleItems(ids, at) })
	if err == nil {
		a.dismissNotifications(ids...)
		a.wakeScheduler()
	}
	return items, err
}

// ScheduleItemRepeat sets an item's status to scheduled for at (Unix
// milliseconds), recurring by the rule repeat, such as weekly:1,4@09:00
// (see store.ParseRepeat), or, with repeat "", once.
func (a *Atlas) ScheduleItemRepeat(id, at int64, repeat string) (store.Item, error) {
	it, err := a.editItem(func(db *store.Store) (store.Item, error) { return db.ScheduleItemRepeat(id, at, repeat) })
	if err == nil {
		a.dismissNotifications(id)
		a.wakeScheduler()
	}
	return it, err
}

// ScheduleItemsRepeat schedules each item in ids as ScheduleItemRepeat does.
func (a *Atlas) ScheduleItemsRepeat(ids []int64, at int64, repeat string) ([]store.Item, error) {
	items, err := a.editItems(func(db *store.Store) ([]store.Item, error) { return db.ScheduleItemsRepeat(ids, at, repeat) })
	if err == nil {
		a.dismissNotifications(ids...)
		a.wakeScheduler()
	}
	return items, err
}

// UndoRound takes back the last round a recurring item finished: it goes
// back to that round's time, doing again when the round was started.
func (a *Atlas) UndoRound(id int64) (store.Item, error) {
	it, err := a.editItem(func(db *store.Store) (store.Item, error) { return db.UndoRound(id) })
	if err == nil {
		a.wakeScheduler()
	}
	return it, err
}

// ItemRounds returns how many rounds a recurring item has finished, and
// the last of them.
func (a *Atlas) ItemRounds(id int64) (store.Rounds, error) {
	db, err := a.store()
	if err != nil {
		return store.Rounds{}, err
	}
	return db.ItemRounds(id)
}

// SnoozeItem reschedules an item to a later time at (Unix milliseconds) and
// clears its previous reminder mark.
func (a *Atlas) SnoozeItem(id, at int64) (store.Item, error) {
	it, err := a.editItem(func(db *store.Store) (store.Item, error) { return db.SnoozeItem(id, at) })
	if err == nil {
		a.dismissNotifications(id)
		a.wakeScheduler()
	}
	return it, err
}

// UnscheduleItem clears an item's schedule and returns a scheduled item to
// to do.
func (a *Atlas) UnscheduleItem(id int64) (store.Item, error) {
	it, err := a.editItem(func(db *store.Store) (store.Item, error) { return db.UnscheduleItem(id) })
	if err == nil {
		a.dismissNotifications(id)
	}
	return it, err
}

// DueItems returns every scheduled item across all organizations whose
// scheduled time has arrived, soonest first.
func (a *Atlas) DueItems() ([]store.DueItem, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.DueItems()
}

func (a *Atlas) dismissNotifications(ids ...int64) {
	if a.tx != nil {
		a.tx.dismiss = append(a.tx.dismiss, ids...)
		return
	}
	if a.app != nil && a.app.sched != nil {
		a.app.sched.dismiss(ids...)
	}
}

func (a *Atlas) wakeScheduler() {
	if a.tx != nil {
		a.tx.wake = true
		return
	}
	if a.app != nil && a.app.sched != nil {
		a.app.sched.triggerCheck()
	}
}

// ReopenItem takes a done item back to the status it had before: doing,
// with the time it started, when it was done while doing; else to do.
func (a *Atlas) ReopenItem(id int64) (store.Item, error) {
	return a.editItem(func(db *store.Store) (store.Item, error) { return db.ReopenItem(id) })
}

func (a *Atlas) editItem(fn func(*store.Store) (store.Item, error)) (store.Item, error) {
	db, err := a.store()
	if err != nil {
		return store.Item{}, err
	}
	it, err := fn(db)
	if err == nil {
		a.changed(it.ProjectID)
	}
	return it, err
}

// MoveItem moves an item, with the items under it, right before or after
// anchorID among the anchor's siblings, or inside the anchor as its last
// child.
func (a *Atlas) MoveItem(id, anchorID int64, place store.Place) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	if err := db.MoveItem(id, anchorID, place); err != nil {
		return err
	}
	if it, err := db.Item(id); err == nil {
		a.changed(it.ProjectID)
	}
	return nil
}

// MergeItems puts the item id and the item targetID under a new parent in
// the target's place, and returns the parent. Its title is the first 6
// characters of the target's and how many children it has.
func (a *Atlas) MergeItems(id, targetID int64) (store.Item, error) {
	return a.editItem(func(db *store.Store) (store.Item, error) {
		parent, undo, err := db.MergeItemsUndoable(id, targetID)
		if err == nil {
			a.mergeMu.Lock()
			a.lastMerge = &undo
			a.mergeMu.Unlock()
		}
		return parent, err
	})
}

// UnmergeItems takes back the last merge, the one that made parentID: the
// two items go back where they were and the parent is deleted. It refuses
// when the parent has changed since, or another merge came after. It
// returns the two items.
func (a *Atlas) UnmergeItems(parentID int64) ([]store.Item, error) {
	a.mergeMu.Lock()
	defer a.mergeMu.Unlock()
	if a.lastMerge == nil || a.lastMerge.ParentID != parentID {
		return nil, errors.New("只能撤回最近一次合并")
	}
	undo := *a.lastMerge
	items, err := a.editItems(func(db *store.Store) ([]store.Item, error) { return db.UnmergeItems(undo) })
	if err == nil {
		a.lastMerge = nil
	}
	return items, err
}

// MoveItemToProject moves an item, with the items under it, to another
// project, at the top level and without a module.
func (a *Atlas) MoveItemToProject(id, projectID int64) (store.Item, error) {
	db, err := a.store()
	if err != nil {
		return store.Item{}, err
	}
	before, err := db.Item(id)
	if err != nil {
		return before, err
	}
	it, err := db.MoveItemToProject(id, projectID)
	if err == nil {
		a.changed(before.ProjectID)
		a.changed(projectID)
	}
	return it, err
}

// DeleteItem deletes an item for good, past the trash. Its children move
// up a level, into its place.
func (a *Atlas) DeleteItem(id int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	it, err := db.Item(id)
	if err != nil {
		return err
	}
	if err := db.DeleteItem(id); err != nil {
		return err
	}
	a.dismissNotifications(id)
	a.changed(it.ProjectID)
	return nil
}

// SetItemsType changes the kind of the items ids, all at once: when one
// fails, none changes.
func (a *Atlas) SetItemsType(ids []int64, itemType store.ItemType) ([]store.Item, error) {
	return a.editItems(func(db *store.Store) ([]store.Item, error) { return db.SetItemsType(ids, itemType) })
}

// SetItemsModule puts the items ids in a module of their project, or in
// none when moduleID is 0, all at once: when one fails, none changes.
func (a *Atlas) SetItemsModule(ids []int64, moduleID int64) ([]store.Item, error) {
	return a.editItems(func(db *store.Store) ([]store.Item, error) { return db.SetItemsModule(ids, moduleID) })
}

func (a *Atlas) editItems(fn func(*store.Store) ([]store.Item, error)) ([]store.Item, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	items, err := fn(db)
	if err == nil {
		projects := make([]int64, 0, len(items))
		for _, it := range items {
			projects = append(projects, it.ProjectID)
		}
		a.changedAll(projects)
	}
	return items, err
}

// MoveItemsToProject moves the items ids, with the items under them, to
// another project, in their order, at the top level and without a module,
// all at once: when one fails, none moves. Those under another of ids go
// along with it, under it.
func (a *Atlas) MoveItemsToProject(ids []int64, projectID int64) ([]store.Item, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	from, err := projectsOf(db, ids)
	if err != nil {
		return nil, err
	}
	items, err := db.MoveItemsToProject(ids, projectID)
	if err == nil {
		a.changedAll(append(from, projectID))
	}
	return items, err
}

// DeleteItems deletes the items ids for good, past the trash, all at
// once: when one fails, none is deleted. Children not deleted move up into
// the place of the nearest item above them that stays.
func (a *Atlas) DeleteItems(ids []int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	from, err := projectsOf(db, ids)
	if err != nil {
		return err
	}
	if err := db.DeleteItems(ids); err != nil {
		return err
	}
	a.dismissNotifications(ids...)
	a.changedAll(from)
	return nil
}

// ---- Trash ----

// TrashItems moves the items ids to the trash, in their order, all at
// once: when one fails, none moves. Each one's children not trashed move
// up a level, into its place, as with DeleteItems. It returns the batch,
// which RestoreBatch takes to undo it.
func (a *Atlas) TrashItems(ids []int64) (int64, error) {
	db, err := a.store()
	if err != nil {
		return 0, err
	}
	from, err := projectsOf(db, ids)
	if err != nil {
		return 0, err
	}
	batch, err := db.TrashItems(ids)
	if err != nil {
		return 0, err
	}
	a.dismissNotifications(ids...)
	a.changedAll(from)
	return batch, nil
}

// Trash returns the items in the trash of every project, the last deleted
// first.
func (a *Atlas) Trash() ([]store.TrashEntry, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.Trash()
}

// TrashCount returns how many items the trash holds.
func (a *Atlas) TrashCount() (int, error) {
	db, err := a.store()
	if err != nil {
		return 0, err
	}
	return db.TrashCount()
}

// RestoreTrash puts the items of the trash entries ids back where they
// were, with the children that moved up when they went, all at once: when
// one fails, none comes back. Without its parent, an item goes to the end
// of its project's top level; without its module, it is 未分类.
func (a *Atlas) RestoreTrash(ids []int64) ([]store.Item, error) {
	return a.restore(func(db *store.Store) ([]store.Item, error) { return db.RestoreTrash(ids) })
}

// RestoreBatch puts back the items TrashItems moved to the trash together,
// as RestoreTrash does: what undoing a deletion does.
func (a *Atlas) RestoreBatch(batch int64) ([]store.Item, error) {
	return a.restore(func(db *store.Store) ([]store.Item, error) { return db.RestoreBatch(batch) })
}

func (a *Atlas) restore(fn func(*store.Store) ([]store.Item, error)) ([]store.Item, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	items, err := fn(db)
	if err != nil {
		return nil, err
	}
	projects := make([]int64, 0, len(items))
	for _, it := range items {
		projects = append(projects, it.ProjectID)
	}
	a.changedAll(projects)
	return items, nil
}

// PurgeTrash deletes the trash entries ids for good.
func (a *Atlas) PurgeTrash(ids []int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	if err := db.PurgeTrash(ids); err != nil {
		return err
	}
	a.changed(0)
	return nil
}

// EmptyTrash deletes everything in the trash for good and returns how many
// items there were.
func (a *Atlas) EmptyTrash() (int, error) {
	db, err := a.store()
	if err != nil {
		return 0, err
	}
	n, err := db.EmptyTrash()
	if err == nil {
		a.changed(0)
	}
	return n, err
}

// ---- Prerequisites and the flow chart ----

// Deps returns the prerequisites between the items of a project: each
// toId waits for its fromId.
func (a *Atlas) Deps(projectID int64) ([]store.Dep, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.Deps(projectID)
}

// AddDep makes the item toID wait for the item fromID, of the same project.
// It fails when they are one item, one sits under the other, or it would
// close a loop; when it is there already, it returns it.
func (a *Atlas) AddDep(fromID, toID int64) (store.Dep, error) {
	db, err := a.store()
	if err != nil {
		return store.Dep{}, err
	}
	d, err := db.AddDep(fromID, toID)
	if err == nil {
		if it, err := db.Item(toID); err == nil {
			a.changed(it.ProjectID)
		}
	}
	return d, err
}

// RemoveDep makes the item toID no longer wait for the item fromID.
func (a *Atlas) RemoveDep(fromID, toID int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	if err := db.RemoveDep(fromID, toID); err != nil {
		return err
	}
	if it, err := db.Item(toID); err == nil {
		a.changed(it.ProjectID)
	}
	return nil
}

// Canvas returns where the items of a project sit on its flow chart; those
// it leaves out have no place yet, and the chart lays them out itself.
func (a *Atlas) Canvas(projectID int64) ([]store.CanvasSpot, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	return db.Canvas(projectID)
}

// SetCanvas saves where items of a project sit on its flow chart. Only the
// main window shows the chart, which keeps what it saved: no changed event.
func (a *Atlas) SetCanvas(projectID int64, spots []store.CanvasSpot) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	return db.SetCanvas(projectID, spots)
}

// ClearCanvas forgets where the items ids of a project sit on its flow
// chart, which lays them out itself again.
func (a *Atlas) ClearCanvas(projectID int64, ids []int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	return db.ClearCanvas(projectID, ids)
}

// projectsOf returns the project of each of the items ids.
func projectsOf(db *store.Store, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		it, err := db.Item(id)
		if err != nil {
			return nil, err
		}
		out = append(out, it.ProjectID)
	}
	return out, nil
}

// changedAll tells every window about each of the projects once.
func (a *Atlas) changedAll(projectIDs []int64) {
	seen := map[int64]bool{}
	for _, id := range projectIDs {
		if !seen[id] {
			seen[id] = true
			a.changed(id)
		}
	}
}

// ItemText is what copying an item puts on the clipboard: its title, its
// notes, then the items under it as a task list, done ones ticked, the
// notes of each indented under it. descendants are as Store.Descendants
// returns them.
func ItemText(it store.Item, descendants []store.Item) string {
	text := it.Title
	if note := strings.TrimSpace(it.Note); note != "" {
		text += "\n\n" + note
	}
	if len(descendants) == 0 {
		return text
	}
	depth := map[int64]int{it.ID: -1}
	var b strings.Builder
	// Notes stand apart from the items around them by a blank line.
	gap := false
	for _, d := range descendants {
		depth[d.ID] = depth[d.ParentID] + 1
		indent := strings.Repeat("  ", depth[d.ID])
		mark := " "
		if d.Status == store.StatusDone {
			mark = "x"
		}
		if gap {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "\n%s- [%s] %s", indent, mark, d.Title)
		gap = false
		if note := strings.TrimSpace(d.Note); note != "" {
			b.WriteString("\n")
			for _, line := range strings.Split(note, "\n") {
				if line = strings.TrimRight(line, "\r"); line != "" {
					b.WriteString("\n" + indent + "  " + line)
				} else {
					b.WriteString("\n")
				}
			}
			gap = true
		}
	}
	return text + "\n" + b.String()
}

// CopyItem copies an item's title and notes, with the items under it, as
// Markdown, to paste to an AI; ItemsText has it, under its project.
func (a *Atlas) CopyItem(id int64) error {
	return a.CopyItems([]int64{id})
}

// ProjectHeader is the head of what copying items puts on the clipboard:
// the project's name and, when it is bound to one, its folder, so the AI
// knows which project it is and where to work.
func ProjectHeader(p store.Project) string {
	h := "项目：" + p.Name
	if p.FolderPath != "" {
		h += "\n路径：" + p.FolderPath
	}
	return h
}

// ItemsText is what copying the items ids puts on the clipboard: each one
// as ItemText has it, in their order, apart by a rule, under the
// ProjectHeader of its project — once at the top when they are all in one
// project, as they are from a queue. One under another of ids shows only
// in that one's list.
func ItemsText(db *store.Store, ids []int64) (string, error) {
	type entry struct {
		it          store.Item
		descendants []store.Item
	}
	entries := make([]entry, 0, len(ids))
	under := map[int64]bool{}
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		it, err := db.Item(id)
		if err != nil {
			return "", err
		}
		descendants, err := db.Descendants(id)
		if err != nil {
			return "", err
		}
		for _, d := range descendants {
			under[d.ID] = true
		}
		entries = append(entries, entry{it, descendants})
	}
	headers := map[int64]string{}
	for _, e := range entries {
		if _, ok := headers[e.it.ProjectID]; ok {
			continue
		}
		p, err := db.Project(e.it.ProjectID)
		if err != nil {
			return "", err
		}
		headers[e.it.ProjectID] = ProjectHeader(p)
	}
	one := len(headers) == 1
	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		if under[e.it.ID] {
			continue
		}
		text := ItemText(e.it, e.descendants)
		if !one {
			text = headers[e.it.ProjectID] + "\n\n" + text
		}
		parts = append(parts, text)
	}
	text := strings.Join(parts, "\n\n---\n\n")
	if one && len(parts) > 0 {
		text = headers[entries[0].it.ProjectID] + "\n\n" + text
	}
	return text, nil
}

// CopyItems copies the items ids, as ItemsText has them, to paste to an
// AI.
func (a *Atlas) CopyItems(ids []int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	text, err := ItemsText(db, ids)
	if err != nil {
		return err
	}
	mygo.Clipboard.WriteText(withLocalPaths(text, a.app.dataDir))
	return nil
}

// OpenDeeplink opens the link an item is bound to; without one, while
// sub-items share links, the link of the nearest item above it that has one.
func (a *Atlas) OpenDeeplink(id int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	it, err := db.Item(id)
	if err != nil {
		return err
	}
	link, err := itemLink(db, it, shareLinks(db))
	if err != nil {
		return err
	}
	if link == "" {
		return errors.New("这条改进点没有绑定链接")
	}
	return openLink(link)
}

// itemLink is the link an item opens: its own; without one, when shared,
// that of the nearest item above it that has one; else "".
func itemLink(db *store.Store, it store.Item, shared bool) (string, error) {
	seen := map[int64]bool{}
	for it.Deeplink == "" && shared && it.ParentID != 0 && !seen[it.ID] {
		seen[it.ID] = true
		parent, err := db.Item(it.ParentID)
		if err != nil {
			return "", err
		}
		it = parent
	}
	return it.Deeplink, nil
}

// OpenLink opens a link of the notes with the app the system has for it.
func (a *Atlas) OpenLink(link string) error {
	// A file kept in the app, linked in a note's text.
	if strings.HasPrefix(link, "attachment:") {
		return a.OpenAttachment(link)
	}
	return openLink(link)
}

// openLink opens a link, a file: link as the local file or folder it names.
func openLink(link string) error {
	link, err := store.NormalizeDeeplink(link)
	if err != nil {
		return err
	}
	if link == "" {
		return errors.New("链接是空的")
	}
	if sessions.IsClaudeLink(link) {
		return openClaudeSession(link)
	}
	if path, ok := store.LocalPath(link); ok {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("找不到这个文件或文件夹：%s", path)
		}
		if err := mygo.Shell.OpenPath(path); err != nil {
			return fmt.Errorf("打不开 %s：%w", path, err)
		}
		return nil
	}
	if err := mygo.Shell.OpenExternal(link); err != nil {
		return fmt.Errorf("打不开这个链接，系统里可能没有能打开它的程序：%w", err)
	}
	return nil
}

// ---- Sessions ----

// ListSessions lists the sessions of the source the user set, the newest
// first: those that work in folder or a folder inside it, or all of them
// when all is set or folder is "". None while no source is set.
func (a *Atlas) ListSessions(folder string, all bool) ([]sessions.Session, error) {
	db, err := a.store()
	if err != nil {
		return nil, err
	}
	if all {
		folder = ""
	}
	return a.sessions.In(sessionSource(db), strings.TrimSpace(folder))
}

// SessionsOf finds the sessions links open, by link, to show their names:
// using each link's source, independently of the session picker setting.
func (a *Atlas) SessionsOf(links []string) (map[string]sessions.Session, error) {
	return a.sessions.FindLinks(links), nil
}

// ---- Overview ----

// Overview sums up a project: the progress of its modules, its kinds of
// items, what is doing and what was done.
func (a *Atlas) Overview(projectID int64) (store.Overview, error) {
	db, err := a.store()
	if err != nil {
		return store.Overview{}, err
	}
	return db.Overview(projectID)
}

// ---- Settings ----

// Settings returns the user's preferences.
func (a *Atlas) Settings() (Settings, error) {
	db, err := a.store()
	if err != nil {
		return Settings{}, err
	}
	shortcut, shortcutErr := a.app.keyState(&a.app.capKey)
	bossKey, bossKeyErr := a.app.keyState(&a.app.bossKey)
	s := Settings{
		Shortcut:        shortcut,
		DefaultShortcut: defaultShortcut,
		ShortcutError:   shortcutErr,
		BossKey:         bossKey,
		BossKeyError:    bossKeyErr,
		Theme:           a.theme(db),
		Wallpaper:       wallpaper(db, a.app.dataDir),
		Glass:           glass(db),
		WindowOpacity:   windowOpacity(db),
		ShareLinks:      shareLinks(db),
		SessionSource:   sessionSource(db),
		TrashDays:       trashDays(db),
		AttachMode:      attachMode(db),
		UpdateCheck:     updateCheck(db),
		UpdateInterval:  updateInterval(db),
		OpenAtLogin:     canOpenAtLogin() && mygo.App.OpenAtLogin(),
		CanOpenAtLogin:  canOpenAtLogin(),
		LookDefaults:    lookDefaults,
		DataDir:         a.app.dataDir,
	}
	s.CurrentProjectID = a.settingID(db, keyCurrentProject)
	s.CurrentOrgID = a.currentOrg(db)
	s.MCPTier = mcpTier(db)
	s.MCPScope = mcpScope(db)
	return s, nil
}

func (a *Atlas) theme(db *store.Store) Theme {
	v, _, _ := db.Setting(keyTheme)
	switch Theme(v) {
	case ThemeLight, ThemeDark:
		return Theme(v)
	}
	return ThemeSystem
}

func shareLinks(db *store.Store) bool {
	v, _, _ := db.Setting(keyShareLinks)
	return v != "off"
}

func sessionSource(db *store.Store) sessions.Source {
	v, _, _ := db.Setting(keySessionSource)
	if src := sessions.Source(v); sessions.Valid(src) {
		return src
	}
	return sessions.None
}

func (a *Atlas) settingID(db *store.Store, key string) int64 {
	v, _, _ := db.Setting(key)
	id, _ := strconv.ParseInt(v, 10, 64)
	return id
}

func (a *Atlas) settingsChanged() {
	if s, err := a.Settings(); err == nil {
		_ = SettingsChanged.Broadcast(s)
	}
}

// SetShortcut changes the global shortcut of quick capture. It must differ
// from the boss key. When the new one cannot be registered, the old one
// stays.
func (a *Atlas) SetShortcut(shortcut string) (Settings, error) {
	db, err := a.store()
	if err != nil {
		return Settings{}, err
	}
	shortcut, err = a.app.changeShortcut(&a.app.capKey, &a.app.bossKey, shortcut)
	if err != nil {
		return Settings{}, err
	}
	if err := db.SetSetting(keyShortcut, shortcut); err != nil {
		return Settings{}, err
	}
	a.settingsChanged()
	return a.Settings()
}

// SetBossKey changes the boss key, the global shortcut that hides every
// window at once and brings the main window back; "" clears it. It must
// differ from the shortcut of quick capture. When the new one cannot be
// registered, the old one stays.
func (a *Atlas) SetBossKey(shortcut string) (Settings, error) {
	db, err := a.store()
	if err != nil {
		return Settings{}, err
	}
	if strings.TrimSpace(shortcut) == "" {
		a.app.clearShortcut(&a.app.bossKey, &a.app.capKey)
		shortcut = ""
	} else if shortcut, err = a.app.changeShortcut(&a.app.bossKey, &a.app.capKey, shortcut); err != nil {
		return Settings{}, err
	}
	if err := db.SetSetting(keyBossKey, shortcut); err != nil {
		return Settings{}, err
	}
	a.settingsChanged()
	return a.Settings()
}

// PauseShortcut releases the global shortcuts, quick capture's and the boss
// key, while the user records a new one, so that pressing either reaches
// the page, and takes them back when paused is false.
func (a *Atlas) PauseShortcut(paused bool) error {
	a.app.pauseShortcuts(paused)
	return nil
}

// SetTheme changes the appearance of every window.
func (a *Atlas) SetTheme(theme Theme) (Settings, error) {
	db, err := a.store()
	if err != nil {
		return Settings{}, err
	}
	switch theme {
	case ThemeSystem, ThemeLight, ThemeDark:
	default:
		return Settings{}, fmt.Errorf("未知的主题：%s", theme)
	}
	if err := db.SetSetting(keyTheme, string(theme)); err != nil {
		return Settings{}, err
	}
	applyTheme(theme)
	a.settingsChanged()
	return a.Settings()
}

// SetShareLinks turns on or off sub-items opening the link of the item
// above them when they have none of their own.
func (a *Atlas) SetShareLinks(on bool) (Settings, error) {
	db, err := a.store()
	if err != nil {
		return Settings{}, err
	}
	if err := setShareLinks(db, on); err != nil {
		return Settings{}, err
	}
	a.settingsChanged()
	return a.Settings()
}

func setShareLinks(db *store.Store, on bool) error {
	v := "off"
	if on {
		v = "on"
	}
	return db.SetSetting(keyShareLinks, v)
}

// SetSessionSource picks where the sessions to link items to are read
// from: "claude", "codex" or "codeg"; "" for none.
func (a *Atlas) SetSessionSource(src sessions.Source) (Settings, error) {
	db, err := a.store()
	if err != nil {
		return Settings{}, err
	}
	if err := setSessionSource(db, src); err != nil {
		return Settings{}, err
	}
	a.settingsChanged()
	return a.Settings()
}

func setSessionSource(db *store.Store, src sessions.Source) error {
	if !sessions.Valid(src) {
		return fmt.Errorf("未知的会话来源：%s", src)
	}
	return db.SetSetting(keySessionSource, string(src))
}

// defaultTrashDays is how long items stay in the trash out of the box.
const defaultTrashDays = 30

// trashDayChoices are the days the trash may keep items for; 0 keeps them
// until the user empties it.
var trashDayChoices = []int{0, 7, 30, 90}

func trashDays(db *store.Store) int {
	v, ok, _ := db.Setting(keyTrashDays)
	if !ok {
		return defaultTrashDays
	}
	n, err := strconv.Atoi(v)
	if err != nil || !slices.Contains(trashDayChoices, n) {
		return defaultTrashDays
	}
	return n
}

// SetTrashDays changes how many days items stay in the trash before they
// are deleted for good: 7, 30 or 90, or 0 to keep them until the user
// empties it. Those in the trash longer go at once.
func (a *Atlas) SetTrashDays(days int) (Settings, error) {
	db, err := a.store()
	if err != nil {
		return Settings{}, err
	}
	if !slices.Contains(trashDayChoices, days) {
		return Settings{}, errors.New("回收站只能保留 7、30、90 天，或者一直保留")
	}
	if err := db.SetSetting(keyTrashDays, strconv.Itoa(days)); err != nil {
		return Settings{}, err
	}
	a.purgeOldTrash(db)
	a.settingsChanged()
	return a.Settings()
}

// purgeOldTrash deletes for good the items in the trash longer than the
// user keeps them.
func (a *Atlas) purgeOldTrash(db *store.Store) {
	days := trashDays(db)
	if days == 0 {
		return
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
	n, err := db.PurgeTrashBefore(cutoff)
	if err != nil {
		log.Println("emptying the old trash:", err)
		return
	}
	if n > 0 {
		log.Printf("deleted %d items in the trash longer than %d days", n, days)
		a.changed(0)
	}
}

// purgeTrashLater runs purgeOldTrash once the app has settled, off the way
// of its windows, then every few hours: the app stays in the tray for days.
func (a *Atlas) purgeTrashLater(db *store.Store) {
	time.AfterFunc(5*time.Second, func() {
		a.purgeOldTrash(db)
		for range time.Tick(6 * time.Hour) {
			a.purgeOldTrash(db)
		}
	})
}

// SetCurrentProject records the project open in the main window, which
// quick capture adds items to unless the user picks another.
func (a *Atlas) SetCurrentProject(id int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	return db.SetSetting(keyCurrentProject, strconv.FormatInt(id, 10))
}

// SetCurrentOrg records the organization open in the main window, whose
// projects quick capture lists.
func (a *Atlas) SetCurrentOrg(id int64) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	return db.SetSetting(keyCurrentOrg, strconv.FormatInt(id, 10))
}

// currentOrg is the organization open in the main window: 个人 until the
// user switches, or when the one recorded is gone.
func (a *Atlas) currentOrg(db *store.Store) int64 {
	if id := a.settingID(db, keyCurrentOrg); id != 0 {
		if _, err := db.Org(id); err == nil {
			return id
		}
	}
	return store.PersonalOrg
}

// canOpenAtLogin is false in development builds, whose program is a
// temporary build.
func canOpenAtLogin() bool { return !mygo.IsDev() }

// SetOpenAtLogin makes the app start in the tray when the user logs in, or
// stops it from doing so. Development builds cannot.
func (a *Atlas) SetOpenAtLogin(on bool) (Settings, error) {
	if !canOpenAtLogin() {
		return Settings{}, errors.New("开发版本不能设置开机自动启动")
	}
	if err := mygo.App.SetOpenAtLogin(on); err != nil {
		return Settings{}, fmt.Errorf("设置开机自动启动失败：%w", err)
	}
	a.settingsChanged()
	return a.Settings()
}

// OpenDataFolder opens the folder of the database in the file manager.
func (a *Atlas) OpenDataFolder() error {
	if err := mygo.Shell.OpenPath(a.app.dataDir); err != nil {
		return fmt.Errorf("打不开数据文件夹：%w", err)
	}
	return nil
}

// ---- Quick capture ----

// captureState picks the organization and project quick capture starts
// with.
func (a *Atlas) captureState() CaptureState {
	db, err := a.store()
	if err != nil {
		return CaptureState{Status: store.StatusTodo}
	}
	st := a.captureStateIn(db)
	st.Status = store.StatusTodo
	return st
}

func (a *Atlas) captureStateIn(db *store.Store) CaptureState {
	org := a.currentOrg(db)
	projects, err := db.Projects()
	if err != nil {
		return CaptureState{OrgID: org}
	}
	projects = slices.DeleteFunc(projects, func(p store.Project) bool { return p.OrgID != org })
	if len(projects) == 0 {
		return CaptureState{OrgID: org}
	}
	exists := func(id int64) bool {
		for _, p := range projects {
			if p.ID == id {
				return true
			}
		}
		return false
	}
	for _, key := range []string{keyCurrentProject, keyLastCapture} {
		if id := a.settingID(db, key); id != 0 && exists(id) {
			return CaptureState{OrgID: org, ProjectID: id}
		}
	}
	return CaptureState{OrgID: org, ProjectID: projects[0].ID}
}

// CaptureItem adds an item from quick capture, and remembers its project
// for the next capture.
func (a *Atlas) CaptureItem(item store.NewItem) (store.Item, error) {
	it, err := a.CreateItem(item)
	if err != nil {
		return it, err
	}
	if db, err := a.store(); err == nil {
		_ = db.SetSetting(keyLastCapture, strconv.FormatInt(it.ProjectID, 10))
	}
	return it, nil
}

// OpenCapture shows the quick capture panel set to add items to the
// project, module (0 for none) and status given, as the + on a section of
// the queue does. The project must exist; its organization is the one the
// panel lists.
func (a *Atlas) OpenCapture(projectID, moduleID int64, status store.ItemStatus) error {
	db, err := a.store()
	if err != nil {
		return err
	}
	p, err := db.Project(projectID)
	if err != nil {
		return err
	}
	switch status {
	case "":
		status = store.StatusTodo
	case store.StatusTodo, store.StatusDoing, store.StatusDone:
	default:
		return fmt.Errorf("未知的状态：%s", status)
	}
	a.app.showCaptureAt(CaptureState{OrgID: p.OrgID, ProjectID: p.ID, ModuleID: moduleID, Status: status, Asked: true})
	return nil
}

// HideCapture hides the quick capture panel.
func (a *Atlas) HideCapture() {
	a.app.hideCapture()
}

// ShowMain brings the main window to the front, as from quick capture
// when there is no project yet.
func (a *Atlas) ShowMain() {
	a.app.hideCapture()
	a.app.showMain()
}
