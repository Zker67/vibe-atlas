package mcp

import (
	"time"

	"github.com/Zker67/vibe-atlas/internal/store"
)

// Labels, as the app shows them.
var (
	statusLabels = map[store.ItemStatus]string{
		store.StatusTodo: "待办", store.StatusScheduled: "定时", store.StatusDoing: "进行中", store.StatusDone: "完成",
	}
	typeLabels = map[store.ItemType]string{
		store.TypeImprove: "改进", store.TypeBug: "bug", store.TypeFeature: "新需求",
	}
	stageLabels = map[store.ProjectStage]string{
		store.StagePlanning: "立项中", store.StageDeveloping: "开发中", store.StageTesting: "测试中",
		store.StageLive: "上线中", store.StagePaused: "搁置中", store.StageFinished: "完结",
	}
)

// timeText writes Unix milliseconds as local ISO 8601, "" for 0.
func timeText(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).Format(time.RFC3339)
}

// OrgView is an organization.
type OrgView struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Personal bool   `json:"personal,omitempty"`
	// Projects counts its projects, without its chores.
	Projects int `json:"projects"`
}

// ProjectView is a project, or an organization's chores (kind chores).
type ProjectView struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	OrgID   int64  `json:"orgId"`
	OrgName string `json:"orgName"`
	// Kind is project, or chores: the organization's 杂务, which has no
	// stage and no folder.
	Kind       string       `json:"kind"`
	Stage      string       `json:"stage,omitempty"`
	StageLabel string       `json:"stageLabel,omitempty"`
	Folder     string       `json:"folder,omitempty"`
	Counts     store.Counts `json:"counts"`
	// UpdatedAt is when the project itself last changed, in Unix
	// milliseconds: give it as expectedUpdatedAt to replace the
	// description.
	UpdatedAt int64           `json:"updatedAt"`
	AIChange  *store.AIChange `json:"aiChange,omitempty"`
}

func projectView(p store.Project, orgs map[int64]store.Org) ProjectView {
	v := ProjectView{ID: p.ID, Name: p.Name, OrgID: p.OrgID, OrgName: orgs[p.OrgID].Name, Kind: string(p.Kind),
		Folder: p.FolderPath, Counts: p.Counts, UpdatedAt: p.UpdatedAt, AIChange: p.AIChange}
	if p.Kind != store.KindChores {
		v.Stage, v.StageLabel = string(p.Stage), stageLabels[p.Stage]
	}
	return v
}

// ItemLine is an item in a list: what tells it apart and where it stands,
// without its notes. get_item gives the rest.
type ItemLine struct {
	ID int64 `json:"id"`
	// Where is 组织 › 项目, in lists across projects.
	Where    string `json:"where,omitempty"`
	ParentID int64  `json:"parentId,omitempty"`
	Depth    int    `json:"depth,omitempty"`
	Title    string `json:"title"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	Module   string `json:"module,omitempty"`
	// Prerequisites are the items this one waits for, in list_items.
	Prerequisites []int64 `json:"prerequisites,omitempty"`
	HasNote       bool    `json:"hasNote,omitempty"`
	HasLink       bool    `json:"hasLink,omitempty"`
	// ScheduledAt is set on a scheduled item, and Due once its time came.
	ScheduledAt string `json:"scheduledAt,omitempty"`
	Due         bool   `json:"due,omitempty"`
	// Repeat is the rule of a recurring item (as weekly:1,4@09:00) and
	// RepeatLabel says it in words (每周一、周四 09:00).
	Repeat      string `json:"repeat,omitempty"`
	RepeatLabel string `json:"repeatLabel,omitempty"`
	// Ready marks, among the items no prerequisite holds back, those whose
	// prerequisites were all done: 可以开始.
	Ready bool `json:"ready,omitempty"`
	// Mine marks, among the items in progress, those of this conversation.
	Mine bool `json:"mine,omitempty"`
}

func itemLine(it store.Item, modules map[int64]string) ItemLine {
	v := ItemLine{ID: it.ID, ParentID: it.ParentID, Title: it.Title, Type: string(it.Type), Status: string(it.Status),
		Module: modules[it.ModuleID], HasNote: it.Note != "", HasLink: it.Deeplink != ""}
	if it.Status == store.StatusScheduled {
		v.ScheduledAt = timeText(it.ScheduledAt)
		v.Due = isDue(it)
	}
	v.Repeat, v.RepeatLabel = it.Repeat, store.RepeatLabel(it.Repeat)
	return v
}

func isDue(it store.Item) bool {
	return it.Status == store.StatusScheduled && it.ScheduledAt > 0 && it.ScheduledAt <= time.Now().UnixMilli()
}

// ItemView is an item, without its notes: in get_item and what the tools
// that change items return.
type ItemView struct {
	ID int64 `json:"id"`
	// Where is 组织 › 项目, in lists across projects.
	Where       string `json:"where,omitempty"`
	ProjectID   int64  `json:"projectId"`
	ParentID    int64  `json:"parentId,omitempty"`
	Depth       int    `json:"depth,omitempty"`
	Title       string `json:"title"`
	Type        string `json:"type"`
	TypeLabel   string `json:"typeLabel"`
	Status      string `json:"status"`
	StatusLabel string `json:"statusLabel"`
	ModuleID    int64  `json:"moduleId,omitempty"`
	Module      string `json:"module,omitempty"`
	Deeplink    string `json:"deeplink,omitempty"`
	// Prerequisites are the items this one waits for.
	Prerequisites []int64 `json:"prerequisites,omitempty"`
	HasNote       bool    `json:"hasNote,omitempty"`
	StartedAt     string  `json:"startedAt,omitempty"`
	DoneAt        string  `json:"doneAt,omitempty"`
	ScheduledAt   string  `json:"scheduledAt,omitempty"`
	// Due is set on a scheduled item whose time came.
	Due bool `json:"due,omitempty"`
	// Repeat is the rule of a recurring item, RepeatLabel says it in
	// words: done, it comes back scheduled for the next time of the rule.
	Repeat      string `json:"repeat,omitempty"`
	RepeatLabel string `json:"repeatLabel,omitempty"`
	// UpdatedAt is when the item last changed, in Unix milliseconds: give
	// it as expectedUpdatedAt to replace the notes.
	UpdatedAt int64           `json:"updatedAt"`
	AIChange  *store.AIChange `json:"aiChange,omitempty"`
	// Similar are items to do of the project whose title is like this
	// one's, set on the items create_items made: tell the user.
	Similar []ItemRef `json:"similar,omitempty"`
}

func itemView(it store.Item, modules map[int64]string) ItemView {
	return ItemView{
		ID: it.ID, ProjectID: it.ProjectID, ParentID: it.ParentID, Title: it.Title,
		Type: string(it.Type), TypeLabel: typeLabels[it.Type], Status: string(it.Status), StatusLabel: statusLabels[it.Status],
		ModuleID: it.ModuleID, Module: modules[it.ModuleID], Deeplink: it.Deeplink, HasNote: it.Note != "",
		StartedAt: timeText(it.StartedAt), DoneAt: timeText(it.DoneAt), ScheduledAt: timeText(it.ScheduledAt),
		Due: isDue(it), Repeat: it.Repeat, RepeatLabel: store.RepeatLabel(it.Repeat), UpdatedAt: it.UpdatedAt, AIChange: it.AIChange,
	}
}

// ItemRef names an item.
type ItemRef struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

func itemRef(it store.Item) ItemRef {
	return ItemRef{ID: it.ID, Title: it.Title, Status: string(it.Status)}
}

// ProjectRef names a project.
type ProjectRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Kind is project, or chores.
	Kind string `json:"kind"`
}
