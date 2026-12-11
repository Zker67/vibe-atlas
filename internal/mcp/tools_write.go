package mcp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/sessions"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// maxBatch is how many items a tool changes at once at most.
const maxBatch = 50

// record keeps a change the calling app made; at is the updated_at it left
// on its target, or 0 for now, and prevAt the one before, which undoing
// the change puts back.
func (c *call) record(action, target string, id, projectID, at, prevAt int64, before, after any) {
	_ = c.s.b.RecordAIChange(store.AIChangeDraft{At: at, Client: c.client, Session: c.session, PrevAt: prevAt,
		Action: action, Target: target, TargetID: id, ProjectID: projectID, Before: before, After: after})
}

// maxImages is how many pictures a tool puts in a note at once at most.
const maxImages = 10

// withImages puts the pictures at paths, on this machine, after text, one
// per line, as pictures pasted in a note.
func (c *call) withImages(text string, paths []string) (string, error) {
	if len(paths) > maxImages {
		return "", fmt.Errorf("一次最多放 %d 张图片", maxImages)
	}
	var lines []string
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			return "", fmt.Errorf("图片要用完整路径：%s", p)
		}
		name, err := c.s.b.SaveImageFile(p)
		if err != nil {
			return "", fmt.Errorf("%s：%w", filepath.Base(p), err)
		}
		lines = append(lines, "![]("+imageRef+name+")")
	}
	if len(lines) == 0 {
		return text, nil
	}
	if strings.TrimSpace(text) == "" {
		return strings.Join(lines, "\n"), nil
	}
	return strings.TrimRight(text, "\r\n\t ") + "\n\n" + strings.Join(lines, "\n"), nil
}

// imageRef is how notes refer to the pictures the app keeps.
const imageRef = "image:"

// sessionFresh is how recently the conversation found by its folder must
// have changed to be taken as the calling app's.
const sessionFresh = 30 * time.Minute

// sessionLink is the link to the calling app's conversation: the one the
// bridge was told of, else the newest one of the app in the folder it
// works in.
func (c *call) sessionLink() (string, error) {
	if _, _, ok := sessions.Parse(c.agentSession); ok {
		return c.agentSession, nil
	}
	name := strings.ToLower(c.client)
	src := sessions.None
	switch {
	case strings.Contains(name, "claude"):
		src = sessions.Claude
	case strings.Contains(name, "codex"):
		src = sessions.Codex
	}
	if src != sessions.None && c.cwd != "" {
		list, err := c.s.b.Sessions(src)
		if err == nil {
			for _, x := range list {
				if normPath(x.Cwd) == normPath(c.cwd) && time.Since(time.UnixMilli(x.UpdatedAt)) < sessionFresh {
					return x.Link, nil
				}
			}
		}
	}
	return "", fmt.Errorf("拿不到你当前对话的链接（%s 没有告诉 Vibe Atlas 对话 id）。知道链接的话请直接写进 deeplink，比如 claude-session:<会话 id>、codex://threads/<id>", c.client)
}

// spot is where an item sits, to put it back: its project, module, parent
// and the items right before and after it.
func (c *call) spot(it store.Item) map[string]any {
	m := map[string]any{"projectId": it.ProjectID, "parentId": it.ParentID, "moduleId": it.ModuleID}
	items, err := c.s.b.Items(it.ProjectID)
	if err != nil {
		return m
	}
	var siblings []store.Item
	for _, x := range items {
		if x.ParentID == it.ParentID {
			siblings = append(siblings, x)
		}
	}
	slices.SortFunc(siblings, func(a, b store.Item) int {
		return cmp.Or(cmp.Compare(a.SortOrder, b.SortOrder), cmp.Compare(a.ID, b.ID))
	})
	i := slices.IndexFunc(siblings, func(x store.Item) bool { return x.ID == it.ID })
	if i > 0 {
		m["prev"] = siblings[i-1].ID
	}
	if i >= 0 && i+1 < len(siblings) {
		m["next"] = siblings[i+1].ID
	}
	return m
}

// parseTime reads a time: Unix milliseconds, ISO 8601, or a local
// 2006-01-02 15:04.
func parseTime(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil && ms > 0 {
		return ms, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UnixMilli(), nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.UnixMilli(), nil
		}
	}
	return 0, fmt.Errorf("看不懂时间「%s」：请用 ISO 8601（如 2026-12-12T09:00:00+08:00）或毫秒时间戳", s)
}

func checkIDs(ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("请给出改进点的 id")
	}
	if len(ids) > maxBatch {
		return nil, fmt.Errorf("一次最多改 %d 条", maxBatch)
	}
	out := []int64{}
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// ---- create_items ----

type newItemIn struct {
	Title         string   `json:"title" jsonschema:"标题：一句话说清这件事。"`
	Type          string   `json:"type,omitempty" jsonschema:"类型：improve 改进（默认）/ bug / feature 新需求。"`
	Module        string   `json:"module,omitempty" jsonschema:"模块：id 或名称。不填就是「未分类」。"`
	CreateModule  bool     `json:"createModule,omitempty" jsonschema:"模块不存在时是否新建它。默认不新建，并报错列出现有模块。"`
	Note          string   `json:"note,omitempty" jsonschema:"备注（Markdown）：背景、复现步骤、想法等。"`
	Deeplink      string   `json:"deeplink,omitempty" jsonschema:"链接：AI 对话链接、vscode:// 链接、本地文件路径或网页地址。"`
	LinkSession   bool     `json:"linkSession,omitempty" jsonschema:"为 true 时把你当前这次对话的链接写进链接（用户以后点它回到这次对话）。和 deeplink 二选一。"`
	Images        []string `json:"images,omitempty" jsonschema:"要放进备注的本机图片的完整路径（PNG、JPG、WebP、GIF、BMP，每张不超过 20 MB，最多 10 张），接在备注后面。"`
	Parent        int64    `json:"parent,omitempty" jsonschema:"放在哪条已有改进点下面，作为它的子改进点：改进点 id。"`
	ParentInBatch int      `json:"parentInBatch,omitempty" jsonschema:"放在本次一起新建的第几条下面（从 1 数，必须在它前面）。优先于 parent。"`
	Status        string   `json:"status,omitempty" jsonschema:"初始状态，默认 todo 待办。doing / done / scheduled 需要「完全」权限，而且只在用户要求时使用；scheduled 要带 scheduledAt。"`
	ScheduledAt   string   `json:"scheduledAt,omitempty" jsonschema:"定时提醒的时间（ISO 8601 或毫秒），状态为 scheduled 时必填。"`
}

type createItemsIn struct {
	Project string      `json:"project" jsonschema:"记到哪个项目：id、名称，或项目文件夹里的路径；「杂务」表示当前组织的杂务。"`
	Org     string      `json:"org,omitempty" jsonschema:"项目是「杂务」时属于哪个组织。"`
	Items   []newItemIn `json:"items" jsonschema:"要新建的改进点，一次最多 50 条。一条有问题时整批都不建。"`
}

type itemsOut struct {
	Items []ItemView `json:"items"`
}

func createItems(_ context.Context, c *call, in createItemsIn) (itemsOut, error) {
	if len(in.Items) == 0 {
		return itemsOut{}, fmt.Errorf("没有要新建的改进点")
	}
	if len(in.Items) > maxBatch {
		return itemsOut{}, fmt.Errorf("一次最多新建 %d 条", maxBatch)
	}
	w, err := load(c.s.b)
	if err != nil {
		return itemsOut{}, err
	}
	p, err := w.findProject(in.Project, in.Org)
	if err != nil {
		return itemsOut{}, err
	}
	batch := make([]store.BatchItem, len(in.Items))
	for i, x := range in.Items {
		status := store.ItemStatus(x.Status)
		if (status != "" && status != store.StatusTodo || x.ScheduledAt != "") && !c.tier.Allows(TierFull) {
			return itemsOut{}, denied(c.tier, TierFull)
		}
		if x.LinkSession {
			if x.Deeplink != "" {
				return itemsOut{}, fmt.Errorf("第 %d 条：deeplink 和 linkSession 只能二选一", i+1)
			}
			if x.Deeplink, err = c.sessionLink(); err != nil {
				return itemsOut{}, err
			}
		}
		if x.Note, err = c.withImages(x.Note, x.Images); err != nil {
			return itemsOut{}, fmt.Errorf("第 %d 条：%w", i+1, err)
		}
		b := store.BatchItem{NewItem: store.NewItem{ProjectID: p.ID, ParentID: x.Parent, Type: store.ItemType(x.Type),
			Title: x.Title, Note: x.Note, Deeplink: x.Deeplink, Status: status}, Parent: x.ParentInBatch, CreateModule: x.CreateModule}
		if x.ScheduledAt != "" {
			if b.ScheduledAt, err = parseTime(x.ScheduledAt); err != nil {
				return itemsOut{}, fmt.Errorf("第 %d 条：%w", i+1, err)
			}
		}
		if x.Module != "" {
			if id, err := strconv.ParseInt(x.Module, 10, 64); err == nil {
				if _, ok := w.moduleNames(p.ID)[id]; !ok {
					return itemsOut{}, fmt.Errorf("第 %d 条：这个项目里没有 id 为 %d 的模块", i+1, id)
				}
				b.ModuleID = id
			} else {
				b.Module = x.Module
			}
		}
		batch[i] = b
	}
	items, err := c.s.b.CreateItems(p.ID, batch)
	if err != nil {
		return itemsOut{}, err
	}
	w.modules = map[int64]map[int64]string{} // it may have made modules
	out := itemsOut{Items: []ItemView{}}
	for _, it := range items {
		c.record("create_items", "item", it.ID, it.ProjectID, it.UpdatedAt, 0, nil,
			map[string]any{"title": it.Title, "type": it.Type, "status": it.Status})
		it.AIChange = &store.AIChange{Client: c.client, Action: "create_items", At: it.UpdatedAt}
		out.Items = append(out.Items, w.item(it, false))
	}
	return out, nil
}

// ---- update_item ----

type updateItemIn struct {
	ID                int64    `json:"id" jsonschema:"改进点的 id。"`
	Title             *string  `json:"title,omitempty" jsonschema:"新标题。"`
	Type              *string  `json:"type,omitempty" jsonschema:"新类型：improve 改进 / bug / feature 新需求。"`
	Module            *string  `json:"module,omitempty" jsonschema:"新模块：id 或名称；空字符串表示移到「未分类」。模块必须已经存在（可先用 create_module）。"`
	Deeplink          *string  `json:"deeplink,omitempty" jsonschema:"新链接；空字符串表示去掉链接。"`
	LinkSession       bool     `json:"linkSession,omitempty" jsonschema:"为 true 时把你当前这次对话的链接写进链接（用户以后点它回到这次对话）。和 deeplink 二选一。"`
	Note              *string  `json:"note,omitempty" jsonschema:"备注（Markdown）。默认接在原备注后面；noteMode 为 replace 时整段替换。"`
	Images            []string `json:"images,omitempty" jsonschema:"要放进备注的本机图片的完整路径（PNG、JPG、WebP、GIF、BMP，每张不超过 20 MB，最多 10 张），接在这次写的备注后面。"`
	NoteMode          string   `json:"noteMode,omitempty" jsonschema:"append 追加（默认）或 replace 整段替换。替换时必须带 expectedUpdatedAt。"`
	ExpectedUpdatedAt int64    `json:"expectedUpdatedAt,omitempty" jsonschema:"你读到的 updatedAt（get_item 返回）。带上它，如果这条在你读之后被改过，修改会被拒绝并返回最新内容，避免覆盖。"`
}

type itemOutOne struct {
	Item ItemView `json:"item"`
}

func updateItem(_ context.Context, c *call, in updateItemIn) (itemOutOne, error) {
	if in.Title == nil && in.Type == nil && in.Module == nil && in.Deeplink == nil && in.Note == nil && !in.LinkSession && len(in.Images) == 0 {
		return itemOutOne{}, fmt.Errorf("没有要改的内容")
	}
	if in.LinkSession {
		if in.Deeplink != nil {
			return itemOutOne{}, fmt.Errorf("deeplink 和 linkSession 只能二选一")
		}
		link, err := c.sessionLink()
		if err != nil {
			return itemOutOne{}, err
		}
		in.Deeplink = &link
	}
	replace := false
	switch in.NoteMode {
	case "", "append":
	case "replace":
		replace = true
		if in.ExpectedUpdatedAt == 0 {
			return itemOutOne{}, fmt.Errorf("整段替换备注时必须带 expectedUpdatedAt（先用 get_item 读到最新的备注和 updatedAt）")
		}
	default:
		return itemOutOne{}, fmt.Errorf("noteMode 只能是 append 或 replace")
	}
	b := c.s.b
	it, err := b.Item(in.ID)
	if err != nil {
		return itemOutOne{}, err
	}
	if in.ExpectedUpdatedAt != 0 && it.UpdatedAt != in.ExpectedUpdatedAt {
		return itemOutOne{}, conflict(b.LocalPaths(it.Note), it.UpdatedAt)
	}
	w, err := load(b)
	if err != nil {
		return itemOutOne{}, err
	}
	if len(in.Images) > 0 {
		if in.Note == nil {
			in.Note = new(string)
		}
		if replace {
			return itemOutOne{}, fmt.Errorf("整段替换备注时请把图片写进 note（![](image:…)），不要用 images")
		}
		if *in.Note, err = c.withImages(*in.Note, in.Images); err != nil {
			return itemOutOne{}, err
		}
	}
	prevAt := it.UpdatedAt
	before, after := map[string]any{}, map[string]any{}
	// The notes first: with the time read, before the other fields move it.
	if in.Note != nil {
		if b.Editing("note", it.ID) {
			return itemOutOne{}, editing("备注")
		}
		before["note"] = it.Note
		if it, err = b.WriteItemNote(it.ID, *in.Note, replace, in.ExpectedUpdatedAt); err != nil {
			if cf, ok := store.IsConflict(err); ok {
				return itemOutOne{}, conflict(b.LocalPaths(cf.Current), cf.UpdatedAt)
			}
			return itemOutOne{}, err
		}
		after["note"] = it.Note
	}
	if in.Title != nil {
		before["title"] = it.Title
		if it, err = b.SetItemTitle(it.ID, *in.Title); err != nil {
			return itemOutOne{}, err
		}
		after["title"] = it.Title
	}
	if in.Type != nil {
		before["type"] = it.Type
		if it, err = b.SetItemType(it.ID, store.ItemType(*in.Type)); err != nil {
			return itemOutOne{}, err
		}
		after["type"] = it.Type
	}
	if in.Module != nil {
		var module int64
		if *in.Module != "" && *in.Module != "未分类" {
			if module, err = w.moduleID(it.ProjectID, *in.Module); err != nil {
				return itemOutOne{}, err
			}
		}
		before["moduleId"] = it.ModuleID
		if it, err = b.SetItemModule(it.ID, module); err != nil {
			return itemOutOne{}, err
		}
		after["moduleId"] = it.ModuleID
	}
	if in.Deeplink != nil {
		before["deeplink"] = it.Deeplink
		if it, err = b.SetItemDeeplink(it.ID, *in.Deeplink); err != nil {
			return itemOutOne{}, err
		}
		after["deeplink"] = it.Deeplink
	}
	c.record("update_item", "item", it.ID, it.ProjectID, it.UpdatedAt, prevAt, before, after)
	it.AIChange = &store.AIChange{Client: c.client, Action: "update_item", At: it.UpdatedAt}
	return itemOutOne{Item: w.item(it, false)}, nil
}

// ---- set_item_status ----

type setStatusIn struct {
	IDs         []int64 `json:"ids" jsonschema:"改进点的 id，一次最多 50 条。"`
	Status      string  `json:"status" jsonschema:"todo 待办 / doing 进行中 / done 完成 / scheduled 定时（必须带 scheduledAt）/ reopen 重新打开（回到完成前的状态）。只在用户要求时改状态。"`
	ScheduledAt string  `json:"scheduledAt,omitempty" jsonschema:"定时提醒的时间（ISO 8601 或毫秒），status 为 scheduled 时必填。到点只提醒，不会自动开始。"`
}

type failure struct {
	ID    int64  `json:"id"`
	Error string `json:"error"`
}

type setStatusOut struct {
	Items  []ItemView `json:"items"`
	Failed []failure  `json:"failed,omitempty"`
}

func setItemStatus(_ context.Context, c *call, in setStatusIn) (setStatusOut, error) {
	ids, err := checkIDs(in.IDs)
	if err != nil {
		return setStatusOut{}, err
	}
	var at int64
	switch in.Status {
	case "todo", "doing", "done", "reopen":
	case "scheduled":
		if in.ScheduledAt == "" {
			return setStatusOut{}, fmt.Errorf("定时要带 scheduledAt")
		}
		if at, err = parseTime(in.ScheduledAt); err != nil {
			return setStatusOut{}, err
		}
	default:
		return setStatusOut{}, fmt.Errorf("未知的状态：%s（可以是 todo / doing / done / scheduled / reopen）", in.Status)
	}
	b := c.s.b
	w, err := load(b)
	if err != nil {
		return setStatusOut{}, err
	}
	out := setStatusOut{Items: []ItemView{}}
	for _, id := range ids {
		was, err := b.Item(id)
		if err != nil {
			out.Failed = append(out.Failed, failure{ID: id, Error: err.Error()})
			continue
		}
		var it store.Item
		switch in.Status {
		case "reopen":
			it, err = b.ReopenItem(id)
		case "scheduled":
			it, err = b.ScheduleItem(id, at)
		default:
			it, err = b.SetItemStatus(id, store.ItemStatus(in.Status))
		}
		if err != nil {
			out.Failed = append(out.Failed, failure{ID: id, Error: err.Error()})
			continue
		}
		c.record("set_item_status", "item", it.ID, it.ProjectID, it.UpdatedAt, was.UpdatedAt,
			map[string]any{"status": was.Status, "scheduledAt": was.ScheduledAt, "startedAt": was.StartedAt, "doneAt": was.DoneAt, "doneWith": was.DoneWith},
			map[string]any{"status": it.Status, "scheduledAt": it.ScheduledAt})
		it.AIChange = &store.AIChange{Client: c.client, Action: "set_item_status", At: it.UpdatedAt}
		out.Items = append(out.Items, w.item(it, false))
	}
	if len(out.Items) == 0 {
		msgs := make([]string, len(out.Failed))
		for i, f := range out.Failed {
			msgs[i] = fmt.Sprintf("%d：%s", f.ID, f.Error)
		}
		return out, errors.New(strings.Join(msgs, "\n"))
	}
	return out, nil
}

// ---- update_project ----

type updateProjectIn struct {
	Project           string  `json:"project" jsonschema:"项目：id、名称，或项目文件夹里的路径；「杂务」表示当前组织的杂务。"`
	Org               string  `json:"org,omitempty" jsonschema:"项目是「杂务」时属于哪个组织。"`
	Description       *string `json:"description,omitempty" jsonschema:"项目说明（Markdown）。默认接在原说明后面；descriptionMode 为 replace 时整段替换。"`
	DescriptionMode   string  `json:"descriptionMode,omitempty" jsonschema:"append 追加（默认）或 replace 整段替换。替换时必须带 expectedUpdatedAt。"`
	ExpectedUpdatedAt int64   `json:"expectedUpdatedAt,omitempty" jsonschema:"你读到的项目 updatedAt（get_project 返回）。"`
	Stage             string  `json:"stage,omitempty" jsonschema:"新阶段：planning 立项中 / developing 开发中 / testing 测试中 / live 上线中 / paused 搁置中 / finished 完结。需要「完全」权限，只在用户要求时改。杂务没有阶段。"`
	Name              string  `json:"name,omitempty" jsonschema:"新名称。需要「完全」权限，只在用户要求时改。"`
}

type projectOutOne struct {
	Project     ProjectView `json:"project"`
	Description string      `json:"description"`
}

func updateProject(_ context.Context, c *call, in updateProjectIn) (projectOutOne, error) {
	if in.Description == nil && in.Stage == "" && in.Name == "" {
		return projectOutOne{}, fmt.Errorf("没有要改的内容")
	}
	if (in.Stage != "" || in.Name != "") && !c.tier.Allows(TierFull) {
		return projectOutOne{}, denied(c.tier, TierFull)
	}
	replace := false
	switch in.DescriptionMode {
	case "", "append":
	case "replace":
		replace = true
		if in.ExpectedUpdatedAt == 0 {
			return projectOutOne{}, fmt.Errorf("整段替换项目说明时必须带 expectedUpdatedAt（先用 get_project 读到最新的说明和 updatedAt）")
		}
	default:
		return projectOutOne{}, fmt.Errorf("descriptionMode 只能是 append 或 replace")
	}
	if in.Stage != "" {
		if _, ok := stageLabels[store.ProjectStage(in.Stage)]; !ok {
			return projectOutOne{}, fmt.Errorf("未知的阶段：%s", in.Stage)
		}
	}
	b := c.s.b
	w, err := load(b)
	if err != nil {
		return projectOutOne{}, err
	}
	p, err := w.findProject(in.Project, in.Org)
	if err != nil {
		return projectOutOne{}, err
	}
	if in.ExpectedUpdatedAt != 0 && p.UpdatedAt != in.ExpectedUpdatedAt {
		return projectOutOne{}, conflict(b.LocalPaths(p.Description), p.UpdatedAt)
	}
	prevAt := p.UpdatedAt
	before, after := map[string]any{}, map[string]any{}
	if in.Description != nil {
		if b.Editing("description", p.ID) {
			return projectOutOne{}, editing("项目说明")
		}
		before["description"] = p.Description
		if p, err = b.WriteProjectDescription(p.ID, *in.Description, replace, in.ExpectedUpdatedAt); err != nil {
			if cf, ok := store.IsConflict(err); ok {
				return projectOutOne{}, conflict(b.LocalPaths(cf.Current), cf.UpdatedAt)
			}
			return projectOutOne{}, err
		}
		after["description"] = p.Description
	}
	if in.Stage != "" && store.ProjectStage(in.Stage) != p.Stage {
		before["stage"], before["stageAt"] = p.Stage, p.StageAt
		if p, err = b.SetProjectStage(p.ID, store.ProjectStage(in.Stage)); err != nil {
			return projectOutOne{}, err
		}
		after["stage"], after["stageAt"] = p.Stage, p.StageAt
	}
	if in.Name != "" {
		before["name"] = p.Name
		if p, err = b.RenameProject(p.ID, in.Name); err != nil {
			return projectOutOne{}, err
		}
		after["name"] = p.Name
	}
	c.record("update_project", "project", p.ID, p.ID, p.UpdatedAt, prevAt, before, after)
	p.AIChange = &store.AIChange{Client: c.client, Action: "update_project", At: p.UpdatedAt}
	return projectOutOne{Project: w.project(p), Description: b.LocalPaths(p.Description)}, nil
}

// ---- create_module ----

type createModuleIn struct {
	Project string `json:"project" jsonschema:"项目：id、名称，或项目文件夹里的路径；「杂务」表示当前组织的杂务。"`
	Org     string `json:"org,omitempty" jsonschema:"项目是「杂务」时属于哪个组织。"`
	Name    string `json:"name" jsonschema:"模块名称，比如「武器系统」「UI」。"`
}

type createModuleOut struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Existed is set when the project had the module already.
	Existed bool `json:"existed,omitempty"`
}

func createModule(_ context.Context, c *call, in createModuleIn) (createModuleOut, error) {
	w, err := load(c.s.b)
	if err != nil {
		return createModuleOut{}, err
	}
	p, err := w.findProject(in.Project, in.Org)
	if err != nil {
		return createModuleOut{}, err
	}
	name := strings.TrimSpace(in.Name)
	for id, n := range w.moduleNames(p.ID) {
		if strings.EqualFold(n, name) {
			return createModuleOut{ID: id, Name: n, Existed: true}, nil
		}
	}
	m, err := c.s.b.CreateModule(p.ID, name)
	if err != nil {
		return createModuleOut{}, err
	}
	c.record("create_module", "module", m.ID, p.ID, 0, 0, nil, map[string]any{"name": m.Name})
	return createModuleOut{ID: m.ID, Name: m.Name}, nil
}

// ---- link_items ----

type linkIn struct {
	Before int64 `json:"before" jsonschema:"前置：要先做完的那条改进点的 id。"`
	After  int64 `json:"after" jsonschema:"后续：要等前置做完的那条改进点的 id。两条必须在同一个项目里。"`
	Remove bool  `json:"remove,omitempty" jsonschema:"为 true 时去掉这条前置关系。"`
}

type linkOut struct {
	Before ItemRef `json:"before"`
	After  ItemRef `json:"after"`
	Linked bool    `json:"linked"`
}

func linkItems(_ context.Context, c *call, in linkIn) (linkOut, error) {
	b := c.s.b
	from, err := b.Item(in.Before)
	if err != nil {
		return linkOut{}, err
	}
	to, err := b.Item(in.After)
	if err != nil {
		return linkOut{}, err
	}
	if in.Remove {
		if err := b.RemoveDep(from.ID, to.ID); err != nil {
			return linkOut{}, err
		}
	} else if _, err := b.AddDep(from.ID, to.ID); err != nil {
		return linkOut{}, err
	}
	action := map[bool]string{false: "add", true: "remove"}[in.Remove]
	c.record("link_items", "dep", to.ID, to.ProjectID, 0, 0, nil,
		map[string]any{"before": from.ID, "after": to.ID, "change": action, "beforeTitle": from.Title, "title": to.Title})
	return linkOut{Before: itemRef(from), After: itemRef(to), Linked: !in.Remove}, nil
}

// ---- move_items ----

type moveIn struct {
	IDs     []int64 `json:"ids" jsonschema:"要移动的改进点 id（带着它们的子改进点一起移动），一次最多 50 条。"`
	Project string  `json:"project,omitempty" jsonschema:"移到另一个项目（放在顶层、未分类）：id、名称或路径。和 anchor 二选一。"`
	Org     string  `json:"org,omitempty" jsonschema:"目标是「杂务」时属于哪个组织。"`
	Anchor  int64   `json:"anchor,omitempty" jsonschema:"在同一个项目里，相对哪条改进点移动：它的 id。和 project 二选一。"`
	Place   string  `json:"place,omitempty" jsonschema:"相对 anchor 的位置：before 前面 / after 后面 / inside 成为它的子改进点。"`
}

func moveItems(_ context.Context, c *call, in moveIn) (itemsOut, error) {
	ids, err := checkIDs(in.IDs)
	if err != nil {
		return itemsOut{}, err
	}
	if (in.Project == "") == (in.Anchor == 0) {
		return itemsOut{}, fmt.Errorf("请在 project 和 anchor 里选一个")
	}
	b := c.s.b
	w, err := load(b)
	if err != nil {
		return itemsOut{}, err
	}
	out := itemsOut{Items: []ItemView{}}
	if in.Project != "" {
		p, err := w.findProject(in.Project, in.Org)
		if err != nil {
			return itemsOut{}, err
		}
		was := map[int64]store.Item{}
		spots := map[int64]map[string]any{}
		for _, id := range ids {
			it, err := b.Item(id)
			if err != nil {
				return itemsOut{}, fmt.Errorf("%d：%w", id, err)
			}
			was[id], spots[id] = it, c.spot(it)
		}
		items, err := b.MoveItemsToProject(ids, p.ID)
		if err != nil {
			return itemsOut{}, err
		}
		for _, it := range items {
			// Those under another of ids went along with it: undoing its move brings them back.
			if was[it.ID].ProjectID != it.ProjectID && it.ParentID == 0 {
				c.record("move_items", "item", it.ID, it.ProjectID, 0, was[it.ID].UpdatedAt, spots[it.ID],
					map[string]any{"projectId": it.ProjectID, "parentId": it.ParentID, "title": it.Title})
			}
			out.Items = append(out.Items, w.item(it, true))
		}
		return out, nil
	}
	place := store.Place(in.Place)
	switch place {
	case store.PlaceBefore, store.PlaceInside:
	case store.PlaceAfter:
		// One after another right after the anchor would come out reversed.
		ids = slices.Clone(ids)
		slices.Reverse(ids)
	default:
		return itemsOut{}, fmt.Errorf("place 只能是 before、after 或 inside")
	}
	for _, id := range ids {
		// Where each was right before it moved: undone the last first, each
		// finds the items around it as they were.
		was, err := b.Item(id)
		if err != nil {
			return out, fmt.Errorf("移动 %d：%w", id, err)
		}
		spot := c.spot(was)
		if err := b.MoveItem(id, in.Anchor, place); err != nil {
			return out, fmt.Errorf("移动 %d：%w", id, err)
		}
		it, err := b.Item(id)
		if err != nil {
			return out, err
		}
		c.record("move_items", "item", it.ID, it.ProjectID, 0, was.UpdatedAt, spot,
			map[string]any{"projectId": it.ProjectID, "parentId": it.ParentID, "anchor": in.Anchor, "place": place, "title": it.Title})
	}
	if place == store.PlaceAfter {
		slices.Reverse(ids)
	}
	for _, id := range ids {
		it, err := b.Item(id)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, w.item(it, false))
	}
	return out, nil
}

// ---- trash_items ----

type trashIn struct {
	IDs []int64 `json:"ids" jsonschema:"要移进回收站的改进点 id，一次最多 50 条。它们的子改进点会上移一层留下。只在用户要求删除时使用。"`
}

type trashOut struct {
	// Batch is the batch the trash took them in.
	Batch   int64  `json:"batch"`
	Trashed int    `json:"trashed"`
	Note    string `json:"note"`
}

func trashItems(_ context.Context, c *call, in trashIn) (trashOut, error) {
	ids, err := checkIDs(in.IDs)
	if err != nil {
		return trashOut{}, err
	}
	b := c.s.b
	var was []store.Item
	for _, id := range ids {
		it, err := b.Item(id)
		if err != nil {
			return trashOut{}, fmt.Errorf("%d：%w", id, err)
		}
		was = append(was, it)
	}
	batch, err := b.TrashItems(ids)
	if err != nil {
		return trashOut{}, err
	}
	for _, it := range was {
		c.record("trash_items", "item", it.ID, it.ProjectID, 0, 0, map[string]any{"title": it.Title, "status": it.Status}, map[string]any{"batch": batch})
	}
	return trashOut{Batch: batch, Trashed: len(was), Note: "已移进回收站，用户可以在 Vibe Atlas 的回收站里恢复。"}, nil
}

func writeTools(s *Service) []tool {
	return []tool{
		addTool(s, &sdk.Tool{Name: "create_items", Annotations: writes("记改进点", false, false),
			Description: "把一件或几件要做的事记成改进点（改进 / bug / 新需求），可以带备注、模块、子改进点。一条改进点就是一件可以单独交给 AI 做完的事。"}, createItems),
		addTool(s, &sdk.Tool{Name: "update_item", Annotations: writes("改改进点", false, false),
			Description: "改一条改进点的标题、类型、模块、链接或备注。备注默认追加；整段替换时必须带 expectedUpdatedAt。用户正在编辑这条备注时会被拒绝。"}, updateItem),
		addTool(s, &sdk.Tool{Name: "set_item_status", Annotations: writes("改状态", false, true),
			Description: "改改进点的状态：开始（doing）、完成（done）、退回待办（todo）、定时（scheduled）或重新打开（reopen）。进度由用户掌控：只在用户明确要求时使用。完成一条时，它下面没做完的子改进点会一起完成。"}, setItemStatus),
		addTool(s, &sdk.Tool{Name: "update_project", Annotations: writes("改项目", false, false),
			Description: "改项目说明（默认追加）、阶段或名称。阶段和名称需要「完全」权限，只在用户要求时改。"}, updateProject),
		addTool(s, &sdk.Tool{Name: "create_module", Annotations: writes("新建模块", false, true),
			Description: "在项目里新建一个模块（比如武器系统、UI）。已有同名模块时直接返回它。"}, createModule),
		addTool(s, &sdk.Tool{Name: "link_items", Annotations: writes("设置前置", false, true),
			Description: "设置或去掉两条改进点的先后关系：before 是前置（先做），after 是后续（等前置做完）。只用来提示顺序，不会改状态。子改进点是拆分，前置是先后，两者不同。"}, linkItems),
		addTool(s, &sdk.Tool{Name: "move_items", Annotations: writes("移动改进点", false, false),
			Description: "移动改进点：移到另一个项目（project），或在同一个项目里放到某条的前面、后面或里面（anchor + place）。子改进点跟着走。"}, moveItems),
		addTool(s, &sdk.Tool{Name: "trash_items", Annotations: writes("移进回收站", true, false),
			Description: "把改进点移进回收站（用户可以恢复）。只在用户要求删除时使用，不要为了「整理」删除用户的记录。"}, trashItems),
	}
}
