// Package mcp is Vibe Atlas's MCP server: the tools, guide and resources AI
// apps such as Claude Code and Codex use to read and change the projects on
// this machine, the local HTTP endpoint the running app serves them on, and
// the stdio bridge (`vibe-atlas mcp`) that connects an AI app to it.
//
// The tools change nothing themselves: they go through a Backend, which the
// app implements with the same methods its windows call, so the rules are
// checked in one place and the windows learn of every change.
package mcp

import (
	"github.com/Zker67/vibe-atlas/internal/sessions"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// Backend is what the tools read and change: the running app's Atlas.
// Errors carry messages written for the user, which the tools pass on.
type Backend interface {
	// CurrentOrgID and CurrentProjectID are what the main window shows.
	CurrentOrgID() int64
	CurrentProjectID() int64

	Orgs() ([]store.Org, error)
	Projects() ([]store.Project, error)
	Modules(projectID int64) ([]store.Module, error)
	Items(projectID int64) ([]store.Item, error)
	AllItems() ([]store.Item, error)
	Item(id int64) (store.Item, error)
	Deps(projectID int64) ([]store.Dep, error)
	Overview(projectID int64) (store.Overview, error)
	SearchNotes(query string) ([]store.NoteHit, error)
	DueItems() ([]store.DueItem, error)
	// LocalPaths turns the app's own links to pictures and files in a
	// note (image:, file kept in the app) into paths on this machine.
	LocalPaths(note string) string

	CreateItems(projectID int64, items []store.BatchItem) ([]store.Item, error)
	SetItemTitle(id int64, title string) (store.Item, error)
	SetItemType(id int64, t store.ItemType) (store.Item, error)
	SetItemModule(id, moduleID int64) (store.Item, error)
	SetItemDeeplink(id int64, link string) (store.Item, error)
	WriteItemNote(id int64, text string, replace bool, expected int64) (store.Item, error)
	SetItemStatus(id int64, status store.ItemStatus) (store.Item, error)
	// ScheduleItem keeps the repeat of a recurring item; ScheduleItemRepeat
	// sets it, or clears it with "".
	ScheduleItem(id, at int64) (store.Item, error)
	ScheduleItemRepeat(id, at int64, repeat string) (store.Item, error)
	ItemRounds(id int64) (store.Rounds, error)
	ReopenItem(id int64) (store.Item, error)
	WriteProjectDescription(id int64, text string, replace bool, expected int64) (store.Project, error)
	SetProjectStage(id int64, stage store.ProjectStage) (store.Project, error)
	RenameProject(id int64, name string) (store.Project, error)
	CreateModule(projectID int64, name string) (store.Module, error)
	AddDep(fromID, toID int64) (store.Dep, error)
	RemoveDep(fromID, toID int64) error
	MoveItem(id, anchorID int64, place store.Place) error
	MoveItemsToProject(ids []int64, projectID int64) ([]store.Item, error)
	TrashItems(ids []int64) (int64, error)

	// SaveImageFile keeps the picture at path, on this machine, as a
	// picture pasted in a note, and returns its name: notes refer to it as
	// ![](image:<name>).
	SaveImageFile(path string) (string, error)
	// Sessions lists the conversations of an AI app on this machine, the
	// newest first.
	Sessions(src sessions.Source) ([]sessions.Session, error)
	// AIChanges lists the changes AI apps made, the last first.
	AIChanges(f store.AIChangeFilter) ([]store.AIChangeEntry, error)

	// Editing tells whether the user is writing in the note of item id
	// (kind "note") or the description of project id (kind
	// "description") in a window now.
	Editing(kind string, id int64) bool
	// RecordAIChange keeps a change an AI app made, in the transaction of
	// Atomic the change is made in: it fails outside one.
	RecordAIChange(d store.AIChangeDraft) error

	// Atomic runs fn with a Backend whose every read and change is one
	// transaction: all kept when fn returns nil, none when it fails. The
	// windows learn of the changes once they are kept. fn does the
	// database's work only: the app's other calls wait until it returns.
	Atomic(fn func(Backend) error) error
}
