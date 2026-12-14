package mcp

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/store"
)

// maxNote is how much of a note get_item gives, in characters.
const maxNote = 20000

// list_items gives pageSize items at once unless asked for up to
// maxPageSize.
const (
	pageSize    = 80
	maxPageSize = 200
)

// How many items of each kind get_context and get_project list at most;
// the totals say how many there are, which list_items gives all of.
const (
	maxContextDoing = 50
	maxContextDue   = 30
	maxProjectList  = 30
)

// ---- get_context ----

type contextIn struct {
	Cwd string `json:"cwd,omitempty" jsonschema:"你当前的工作目录（绝对路径）。用来找出绑定了这个文件夹（或它的上级文件夹）的项目。"`
}

type contextOut struct {
	Guide string `json:"guide"`
	Now   string `json:"now"`
	// Tier is the user's setting: read, edit or full.
	Tier      string `json:"tier"`
	TierLabel string `json:"tierLabel"`
	// Scope is which projects this connection may change: all, or folder,
	// the project of the folder the AI app was started in.
	Scope      string `json:"scope"`
	ScopeLabel string `json:"scopeLabel"`
	// Writable are the projects this connection may change, with the
	// scope folder.
	Writable []ProjectRef `json:"writable,omitempty"`
	Tools    []string     `json:"tools"`
	// CurrentOrg is the organization open in the main window.
	CurrentOrg OrgView   `json:"currentOrg"`
	Orgs       []OrgView `json:"orgs"`
	// MatchedProject is the project whose folder holds cwd.
	MatchedProject *ProjectView `json:"matchedProject,omitempty"`
	// OpenProject is the project open in the main window.
	OpenProject *ProjectView `json:"openProject,omitempty"`
	// Doing are the items in progress, in every organization: those of this
	// conversation (mine) first.
	Doing      []ItemLine `json:"doing"`
	DoingTotal int        `json:"doingTotal"`
	// Due are the scheduled items whose time came.
	Due      []ItemLine `json:"due"`
	DueTotal int        `json:"dueTotal"`
}

const contextGuide = "这是 Vibe Atlas 的当前情况。日常使用记住这几条规矩就够：进度由用户掌控，没有用户明确要求时不要改状态；" +
	"新想法记成新的改进点，记之前先 search 看有没有；备注默认追加；改完后告诉用户你改了什么。" +
	"被问到设计理念，或者要拆分、设前置、移动、不确定规则时，再用 get_guide 读对应的主题。"

func getContext(_ context.Context, c *call, in contextIn) (contextOut, error) {
	w, err := load(c.b)
	if err != nil {
		return contextOut{}, err
	}
	scope := c.scope
	out := contextOut{Guide: contextGuide, Now: time.Now().Format(time.RFC3339),
		Tier: string(c.tier), TierLabel: c.tier.Label(), Scope: string(scope), ScopeLabel: scope.Label(),
		Tools: ToolsOf(c.tier), Doing: []ItemLine{}, Due: []ItemLine{}}
	if scope == ScopeFolder {
		out.Writable = []ProjectRef{}
		for _, p := range w.projects {
			if c.mayWrite(w, p.ID) == nil {
				out.Writable = append(out.Writable, ProjectRef{ID: p.ID, Name: p.Name, Kind: string(p.Kind)})
			}
		}
	}
	counts := map[int64]int{}
	for _, p := range w.projects {
		if p.Kind != store.KindChores {
			counts[p.OrgID]++
		}
	}
	for _, o := range w.orgList {
		out.Orgs = append(out.Orgs, OrgView{ID: o.ID, Name: o.Name, Personal: o.Personal, Projects: counts[o.ID]})
	}
	if o, err := w.org(""); err == nil {
		out.CurrentOrg = OrgView{ID: o.ID, Name: o.Name, Personal: o.Personal, Projects: counts[o.ID]}
	}
	if in.Cwd != "" {
		if p, ok := w.projectAt(in.Cwd); ok {
			v := w.project(p)
			out.MatchedProject = &v
		}
	}
	if p, ok := w.byID[c.b.CurrentProjectID()]; ok {
		v := w.project(p)
		out.OpenProject = &v
	}
	all, err := c.b.AllItems()
	if err != nil {
		return out, err
	}
	mine, err := c.mine()
	if err != nil {
		return out, err
	}
	var doing, others []ItemLine
	for _, it := range all {
		if it.Status != store.StatusDoing {
			continue
		}
		v := w.line(it, true)
		if v.Mine = mine.has(it); v.Mine {
			doing = append(doing, v)
		} else {
			others = append(others, v)
		}
	}
	doing = append(doing, others...)
	out.DoingTotal = len(doing)
	out.Doing = append(out.Doing, doing[:min(len(doing), maxContextDoing)]...)
	due, err := c.b.DueItems()
	if err != nil {
		return out, err
	}
	out.DueTotal = len(due)
	for _, d := range due[:min(len(due), maxContextDue)] {
		out.Due = append(out.Due, w.line(d.Item, true))
	}
	return out, nil
}

// conversation is what tells the items of the AI app's conversation:
// the link to it, and the items it changed (not undone).
type conversation struct {
	link    string
	changed map[int64]bool
}

func (m conversation) has(it store.Item) bool {
	return m.link != "" && it.Deeplink == m.link || m.changed[it.ID]
}

// mine finds what this conversation did: by the conversation the bridge
// was told of, which outlives the bridge as the conversation goes on, else
// by the bridge or connection.
func (c *call) mine() (conversation, error) {
	m := conversation{link: c.agentSession, changed: map[int64]bool{}}
	f := store.AIChangeFilter{AgentSession: c.agentSession, Limit: 2000}
	if f.AgentSession == "" {
		if c.session == "" {
			return m, nil
		}
		f.Session = c.session
	}
	list, err := c.b.AIChanges(f)
	if err != nil {
		return m, err
	}
	for _, e := range list {
		if e.Target == "item" && e.UndoneAt == 0 {
			m.changed[e.TargetID] = true
		}
	}
	return m, nil
}

// ---- list_projects ----

type listProjectsIn struct {
	Org             string `json:"org,omitempty" jsonschema:"只列这个组织的项目：组织 id 或名称。不填就列出所有组织的项目。"`
	Stage           string `json:"stage,omitempty" jsonschema:"只列这个阶段的项目：planning 立项中 / developing 开发中 / testing 测试中 / live 上线中 / paused 搁置中 / finished 完结。"`
	IncludeFinished bool   `json:"includeFinished,omitempty" jsonschema:"是否包括已完结的项目，默认不包括（按阶段筛选 finished 时总是包括）。"`
}

type listProjectsOut struct {
	Projects []ProjectView `json:"projects"`
}

func listProjects(_ context.Context, c *call, in listProjectsIn) (listProjectsOut, error) {
	w, err := load(c.b)
	if err != nil {
		return listProjectsOut{}, err
	}
	var org int64
	if in.Org != "" {
		o, err := w.org(in.Org)
		if err != nil {
			return listProjectsOut{}, err
		}
		org = o.ID
	}
	if in.Stage != "" {
		if _, ok := stageLabels[store.ProjectStage(in.Stage)]; !ok {
			return listProjectsOut{}, fmt.Errorf("未知的阶段：%s", in.Stage)
		}
	}
	out := listProjectsOut{Projects: []ProjectView{}}
	for _, p := range w.projects {
		if org != 0 && p.OrgID != org {
			continue
		}
		if in.Stage != "" && (p.Kind == store.KindChores || string(p.Stage) != in.Stage) {
			continue
		}
		if in.Stage == "" && !in.IncludeFinished && p.Stage == store.StageFinished && p.Kind != store.KindChores {
			continue
		}
		out.Projects = append(out.Projects, w.project(p))
	}
	return out, nil
}

// ---- get_project ----

type projectIn struct {
	Project string `json:"project" jsonschema:"项目：id、名称，或项目文件夹里的路径。「杂务」或 chores 表示当前组织的杂务（可以用 org 指定组织）。"`
	Org     string `json:"org,omitempty" jsonschema:"限定项目所属组织的 id 或名称。用「杂务」或 chores 时默认当前组织。"`
}

type stageView struct {
	Stage string `json:"stage"`
	Label string `json:"label"`
	At    string `json:"at"`
}

type moduleView struct {
	ID     int64        `json:"id"`
	Name   string       `json:"name"`
	Counts store.Counts `json:"counts"`
}

type typeCount struct {
	Type   string       `json:"type"`
	Label  string       `json:"label"`
	Counts store.Counts `json:"counts"`
}

type projectOut struct {
	Project     ProjectView  `json:"project"`
	Description string       `json:"description"`
	Stages      []stageView  `json:"stages,omitempty"`
	Modules     []moduleView `json:"modules"`
	Types       []typeCount  `json:"types"`
	Doing       []ItemLine   `json:"doing"`
	DoingTotal  int          `json:"doingTotal"`
	// Ready are 可以开始, as the app shows them: the items to do that waited
	// for prerequisites, all done now.
	Ready      []ItemLine `json:"ready"`
	ReadyTotal int        `json:"readyTotal"`
	// Unblocked are all the items to do no prerequisite holds back, in the
	// order of the queue: what can be done now. Ready are among them,
	// marked ready.
	Unblocked      []ItemLine `json:"unblocked"`
	UnblockedTotal int        `json:"unblockedTotal"`
	Scheduled      []ItemLine `json:"scheduled"`
	ScheduledTotal int        `json:"scheduledTotal"`
	// RecentDone are the ten items done last.
	RecentDone []ItemLine `json:"recentDone"`
}

func getProject(_ context.Context, c *call, in projectIn) (projectOut, error) {
	w, err := load(c.b)
	if err != nil {
		return projectOut{}, err
	}
	p, err := w.findProject(in.Project, in.Org)
	if err != nil {
		return projectOut{}, err
	}
	ov, err := c.b.Overview(p.ID)
	if err != nil {
		return projectOut{}, err
	}
	mods, err := c.b.Modules(p.ID)
	if err != nil {
		return projectOut{}, err
	}
	free, err := unblockedIn(c.b, p.ID)
	if err != nil {
		return projectOut{}, err
	}
	out := projectOut{Project: w.project(p), Description: c.b.LocalPaths(p.Description), Modules: []moduleView{}}
	for _, m := range mods {
		out.Modules = append(out.Modules, moduleView{ID: m.ID, Name: m.Name, Counts: m.Counts})
	}
	if p.Kind != store.KindChores {
		for _, st := range ov.Stages {
			out.Stages = append(out.Stages, stageView{Stage: string(st.Stage), Label: stageLabels[st.Stage], At: timeText(st.At)})
		}
	}
	for _, t := range ov.Types {
		out.Types = append(out.Types, typeCount{Type: string(t.Type), Label: typeLabels[t.Type], Counts: t.Counts})
	}
	lines := func(items []store.Item, limit int) ([]ItemLine, int) {
		out := []ItemLine{}
		for _, it := range items[:min(len(items), limit)] {
			out = append(out, w.line(it, false))
		}
		return out, len(items)
	}
	out.Doing, out.DoingTotal = lines(ov.Doing, maxProjectList)
	out.Ready, out.ReadyTotal = lines(ov.Ready, maxProjectList)
	out.Scheduled, out.ScheduledTotal = lines(ov.Scheduled, maxProjectList)
	out.RecentDone, _ = lines(ov.Done, 10)
	out.Unblocked, out.UnblockedTotal = []ItemLine{}, len(free)
	for _, x := range free[:min(len(free), maxProjectList)] {
		v := w.line(x.item, false)
		v.Depth, v.Ready = x.depth, x.ready
		out.Unblocked = append(out.Unblocked, v)
	}
	return out, nil
}

// free is an item to do that no prerequisite holds back: where it sits,
// and whether it waited for prerequisites, all done now (可以开始).
type free struct {
	item  store.Item
	depth int
	ready bool
}

// unblockedIn lists the items to do of a project that wait for no item not
// done yet, in the order of the queue. get_project and start_next both
// list them, from here.
func unblockedIn(b Backend, projectID int64) ([]free, error) {
	items, err := b.Items(projectID)
	if err != nil {
		return nil, err
	}
	deps, err := b.Deps(projectID)
	if err != nil {
		return nil, err
	}
	status := map[int64]store.ItemStatus{}
	for _, it := range items {
		status[it.ID] = it.Status
	}
	waits, waiting := map[int64]bool{}, map[int64]bool{}
	for _, d := range deps {
		waits[d.ToID] = true
		if status[d.FromID] != store.StatusDone {
			waiting[d.ToID] = true
		}
	}
	var out []free
	for _, x := range treeOrder(items) {
		if x.item.Status == store.StatusTodo && !waiting[x.item.ID] {
			out = append(out, free{item: x.item, depth: x.depth, ready: waits[x.item.ID]})
		}
	}
	return out, nil
}

// ---- list_items ----

type listItemsIn struct {
	Project string   `json:"project" jsonschema:"项目：id、名称，或项目文件夹里的路径；「杂务」表示当前组织的杂务。"`
	Org     string   `json:"org,omitempty" jsonschema:"限定项目所属组织的 id 或名称。"`
	Status  []string `json:"status,omitempty" jsonschema:"只列这些状态：todo 待办 / scheduled 定时 / doing 进行中 / done 完成。不填就列出全部。"`
	Type    []string `json:"type,omitempty" jsonschema:"只列这些类型：improve 改进 / bug / feature 新需求。"`
	Module  string   `json:"module,omitempty" jsonschema:"只列这个模块的：模块 id 或名称；「未分类」表示没有模块的。"`
	Cursor  string   `json:"cursor,omitempty" jsonschema:"上一页返回的 nextCursor，用来翻页。"`
	Limit   int      `json:"limit,omitempty" jsonschema:"一页最多几条，1～200，默认 80。"`
}

type listItemsOut struct {
	Project ProjectView `json:"project"`
	// Items are in the order of the app's queue: each item followed by the
	// items under it (depth tells how deep).
	Items      []ItemLine `json:"items"`
	Total      int        `json:"total"`
	NextCursor string     `json:"nextCursor,omitempty"`
}

func listItems(_ context.Context, c *call, in listItemsIn) (listItemsOut, error) {
	limit := in.Limit
	if limit == 0 {
		limit = pageSize
	}
	if limit < 1 || limit > maxPageSize {
		return listItemsOut{}, fmt.Errorf("%s 要在 1～%d 之间", c.option("limit", "limit"), maxPageSize)
	}
	w, err := load(c.b)
	if err != nil {
		return listItemsOut{}, err
	}
	p, err := w.findProject(in.Project, in.Org)
	if err != nil {
		return listItemsOut{}, err
	}
	for _, s := range in.Status {
		if _, ok := statusLabels[store.ItemStatus(s)]; !ok {
			return listItemsOut{}, fmt.Errorf("未知的状态：%s", s)
		}
	}
	for _, t := range in.Type {
		if _, ok := typeLabels[store.ItemType(t)]; !ok {
			return listItemsOut{}, fmt.Errorf("未知的类型：%s", t)
		}
	}
	module := int64(-1)
	if in.Module != "" {
		if in.Module == "未分类" {
			module = 0
		} else if module, err = w.moduleID(p.ID, in.Module); err != nil {
			return listItemsOut{}, err
		}
	}
	items, err := c.b.Items(p.ID)
	if err != nil {
		return listItemsOut{}, err
	}
	deps, err := c.b.Deps(p.ID)
	if err != nil {
		return listItemsOut{}, err
	}
	waits := map[int64][]int64{}
	for _, d := range deps {
		waits[d.ToID] = append(waits[d.ToID], d.FromID)
	}
	var all []ItemLine
	for _, x := range treeOrder(items) {
		if len(in.Status) > 0 && !slices.Contains(in.Status, string(x.item.Status)) ||
			len(in.Type) > 0 && !slices.Contains(in.Type, string(x.item.Type)) ||
			module >= 0 && x.item.ModuleID != module {
			continue
		}
		v := w.line(x.item, false)
		v.Depth = x.depth
		v.Prerequisites = waits[x.item.ID]
		all = append(all, v)
	}
	start := 0
	if in.Cursor != "" {
		if start, err = strconv.Atoi(in.Cursor); err != nil || start < 0 || start > len(all) {
			return listItemsOut{}, fmt.Errorf("%s 不对，请用上一页返回的 nextCursor", c.option("cursor", "cursor"))
		}
	}
	end := min(start+limit, len(all))
	out := listItemsOut{Project: w.project(p), Items: append([]ItemLine{}, all[start:end]...), Total: len(all)}
	if end < len(all) {
		out.NextCursor = strconv.Itoa(end)
	}
	return out, nil
}

// moduleID finds a module of the project by id or name.
func (w *world) moduleID(projectID int64, ref string) (int64, error) {
	names := w.moduleNames(projectID)
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		if _, ok := names[id]; ok {
			return id, nil
		}
	}
	for id, name := range names {
		if strings.EqualFold(name, ref) {
			return id, nil
		}
	}
	var list []string
	for _, name := range names {
		list = append(list, name)
	}
	slices.Sort(list)
	if len(list) == 0 {
		return 0, fmt.Errorf("这个项目里没有「%s」模块，它还没有任何模块", ref)
	}
	return 0, fmt.Errorf("这个项目里没有「%s」模块。现有的模块：%s", ref, strings.Join(list, "、"))
}

type placed struct {
	item  store.Item
	depth int
}

// treeOrder puts each item right before the items under it: top-level
// items in the order given, children in the user's order.
func treeOrder(items []store.Item) []placed {
	children := map[int64][]store.Item{}
	ids := map[int64]bool{}
	for _, it := range items {
		ids[it.ID] = true
	}
	var top []store.Item
	for _, it := range items {
		if it.ParentID != 0 && ids[it.ParentID] {
			children[it.ParentID] = append(children[it.ParentID], it)
		} else {
			top = append(top, it)
		}
	}
	for _, list := range children {
		slices.SortStableFunc(list, func(a, b store.Item) int { return int(a.SortOrder - b.SortOrder) })
	}
	out := make([]placed, 0, len(items))
	var walk func(it store.Item, depth int)
	walk = func(it store.Item, depth int) {
		out = append(out, placed{it, depth})
		for _, ch := range children[it.ID] {
			walk(ch, depth+1)
		}
	}
	for _, it := range top {
		walk(it, 0)
	}
	return out
}

// ---- get_item ----

type itemIn struct {
	ID int64 `json:"id" jsonschema:"改进点的 id。"`
}

type itemOut struct {
	Item ItemView `json:"item"`
	// Where is 组织 › 项目 › 模块.
	Where string `json:"where"`
	// Note is the item's notes in Markdown, with the pictures and files
	// the app keeps as paths on this machine.
	Note          string    `json:"note"`
	NoteLength    int       `json:"noteLength"`
	NoteTruncated bool      `json:"noteTruncated,omitempty"`
	Parent        *ItemRef  `json:"parent,omitempty"`
	Children      []ItemRef `json:"children"`
	// Prerequisites are the items this one waits for; FollowUps those
	// waiting for it.
	Prerequisites []ItemRef `json:"prerequisites"`
	FollowUps     []ItemRef `json:"followUps"`
	// Rounds are the rounds a recurring item finished: how many, and when
	// the last was done.
	Rounds *roundsView `json:"rounds,omitempty"`
}

type roundsView struct {
	Total int `json:"total"`
	// ThisRule is how many of them the rule it has now counts, toward its
	// 共几次 when it has one.
	ThisRule int    `json:"thisRule"`
	LastDone string `json:"lastDone,omitempty"`
}

func getItem(_ context.Context, c *call, in itemIn) (itemOut, error) {
	it, err := c.b.Item(in.ID)
	if err != nil {
		return itemOut{}, err
	}
	w, err := load(c.b)
	if err != nil {
		return itemOut{}, err
	}
	items, err := c.b.Items(it.ProjectID)
	if err != nil {
		return itemOut{}, err
	}
	deps, err := c.b.Deps(it.ProjectID)
	if err != nil {
		return itemOut{}, err
	}
	byID := map[int64]store.Item{}
	for _, x := range items {
		byID[x.ID] = x
	}
	out := itemOut{Item: w.item(it, false), Where: w.where(it.ProjectID), Children: []ItemRef{}, Prerequisites: []ItemRef{}, FollowUps: []ItemRef{}}
	if m := out.Item.Module; m != "" {
		out.Where += " › " + m
	}
	note := c.b.LocalPaths(it.Note)
	out.NoteLength = utf8.RuneCountInString(note)
	if out.NoteLength > maxNote {
		note = string([]rune(note)[:maxNote])
		out.NoteTruncated = true
	}
	out.Note = note
	if p, ok := byID[it.ParentID]; ok {
		r := itemRef(p)
		out.Parent = &r
	}
	for _, x := range treeOrder(items) {
		if x.item.ParentID == it.ID {
			out.Children = append(out.Children, itemRef(x.item))
		}
	}
	for _, d := range deps {
		if d.ToID == it.ID {
			out.Prerequisites = append(out.Prerequisites, itemRef(byID[d.FromID]))
		}
		if d.FromID == it.ID {
			out.FollowUps = append(out.FollowUps, itemRef(byID[d.ToID]))
		}
	}
	if it.Repeat != "" {
		rounds, err := c.b.ItemRounds(it.ID)
		if err != nil {
			return itemOut{}, err
		}
		out.Rounds = &roundsView{Total: rounds.Total, ThisRule: rounds.ThisRule}
		if len(rounds.Recent) > 0 {
			out.Rounds.LastDone = timeText(rounds.Recent[0].DoneAt)
		}
	}
	return out, nil
}

// ---- search ----

type searchIn struct {
	Query string `json:"query" jsonschema:"要找的文字，多个词用空格分开，每个词都要出现。会找标题和备注。"`
	Org   string `json:"org,omitempty" jsonschema:"只在这个组织里找：id 或名称。不填就找所有组织。"`
	Limit int    `json:"limit,omitempty" jsonschema:"最多返回几条，默认 30。"`
}

type searchHit struct {
	Item ItemLine `json:"item"`
	// Snippet is where the words were found in the notes, when they were.
	Snippet string `json:"snippet,omitempty"`
}

type searchOut struct {
	Hits []searchHit `json:"hits"`
}

func search(_ context.Context, c *call, in searchIn) (searchOut, error) {
	words := strings.Fields(strings.ToLower(in.Query))
	if len(words) == 0 {
		return searchOut{}, fmt.Errorf("请给出要找的文字")
	}
	limit := in.Limit
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	w, err := load(c.b)
	if err != nil {
		return searchOut{}, err
	}
	var org int64
	if in.Org != "" {
		o, err := w.org(in.Org)
		if err != nil {
			return searchOut{}, err
		}
		org = o.ID
	}
	all, err := c.b.AllItems()
	if err != nil {
		return searchOut{}, err
	}
	byID := map[int64]store.Item{}
	out := searchOut{Hits: []searchHit{}}
	seen := map[int64]bool{}
	inOrg := func(it store.Item) bool { return org == 0 || w.byID[it.ProjectID].OrgID == org }
	for _, it := range all {
		byID[it.ID] = it
		title := strings.ToLower(it.Title)
		match := true
		for _, word := range words {
			if !strings.Contains(title, word) {
				match = false
				break
			}
		}
		if match && inOrg(it) && len(out.Hits) < limit {
			out.Hits = append(out.Hits, searchHit{Item: w.line(it, true)})
			seen[it.ID] = true
		}
	}
	notes, err := c.b.SearchNotes(in.Query)
	if err != nil {
		return out, err
	}
	for _, h := range notes {
		it, ok := byID[h.ItemID]
		if !ok || seen[it.ID] || !inOrg(it) || len(out.Hits) >= limit {
			continue
		}
		out.Hits = append(out.Hits, searchHit{Item: w.line(it, true), Snippet: h.Snippet})
	}
	return out, nil
}

// ---- get_guide ----

type guideIn struct {
	Topic string `json:"topic,omitempty" jsonschema:"主题：philosophy 设计初衷和理念 / concepts 概念 / rules 规则 / workflow 推荐用法 / tools 工具怎么用 / all 全部。不填就返回目录：每个主题讲什么、什么时候读。"`
}

type guideOut struct {
	Text string `json:"text"`
}

func getGuide(_ context.Context, _ *call, in guideIn) (guideOut, error) {
	if in.Topic == "" {
		return guideOut{Text: GuideIndex()}, nil
	}
	text, err := Guide(in.Topic)
	return guideOut{Text: text}, err
}

func readTools(s *Service) []tool {
	return []tool{
		addTool(s, &sdk.Tool{Name: "get_context", Annotations: readOnly("当前情况"),
			Description: "开始工作时先调用：返回用户当前打开的组织和项目、你的工作目录对应的项目、所有进行中的改进点、已到点的定时项，以及你现在的权限和能用的工具。"}, getContext),
		addTool(s, &sdk.Tool{Name: "list_projects", Annotations: readOnly("列出项目"),
			Description: "列出项目：阶段、各状态的改进点数量、绑定的文件夹。每个组织还有一个「杂务」（kind 为 chores），放不属于任何项目的事。"}, listProjects),
		addTool(s, &sdk.Tool{Name: "get_project", Annotations: readOnly("项目详情"),
			Description: "读一个项目：项目说明（Markdown）、阶段和阶段历程、模块、类型分布，以及进行中、可以开始（前置都做完了的待办）、定时和最近完成的改进点。"}, getProject),
		addTool(s, &sdk.Tool{Name: "list_items", Annotations: readOnly("列出改进点"),
			Description: "列出一个项目的改进点（不带备注），顺序和 App 里的队列一致：每条后面紧跟它的子改进点，depth 表示层级。可以按状态、类型、模块筛选，每页最多 200 条。"}, listItems),
		addTool(s, &sdk.Tool{Name: "get_item", Annotations: readOnly("改进点详情"),
			Description: "读一条改进点的全部内容：备注（Markdown，图片和附件已换成本机路径）、上级、子改进点、前置和后续。要整段替换备注时，带上这里返回的 item.updatedAt。"}, getItem),
		addTool(s, &sdk.Tool{Name: "search", Annotations: readOnly("搜索"),
			Description: "在所有项目里找改进点：先匹配标题，再匹配备注（带命中的片段）。每条带「组织 › 项目」。"}, search),
		addTool(s, &sdk.Tool{Name: "get_guide", Annotations: readOnly("使用说明"),
			Description: "读 Vibe Atlas 的使用说明：设计初衷和理念、概念、规则、推荐用法、工具怎么用。第一次使用时先读一遍。"}, getGuide),
	}
}
