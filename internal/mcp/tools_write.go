package mcp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/sessions"
	"github.com/Zker67/vibe-atlas/internal/store"
)

// maxBatch is how many items a tool changes at once at most.
const maxBatch = 50

// record keeps a change the calling app made, in the transaction of the
// change: when it cannot be kept, the change is not either. at is the
// updated_at the change left on its target, or 0 for now, and prevAt the
// one before, which undoing the change puts back.
func (c *call) record(action, target string, id, projectID, at, prevAt int64, before, after any) error {
	return c.b.RecordAIChange(store.AIChangeDraft{At: at, Client: c.client, Session: c.session, AgentSession: c.agentSession,
		PrevAt: prevAt, Action: action, Target: target, TargetID: id, ProjectID: projectID, Before: before, After: after})
}

// maxImages is how many pictures a tool puts in a note at once at most.
const maxImages = 10

// withImages puts the pictures at paths, on this machine, after text, one
// per line, as pictures pasted in a note. It keeps them in the app's
// folder: call it before the transaction.
func (c *call) withImages(text string, paths []string) (string, error) {
	if len(paths) > maxImages {
		return "", fmt.Errorf("一次最多放 %d 张图片", maxImages)
	}
	var lines []string
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			return "", fmt.Errorf("图片要用完整路径：%s", p)
		}
		name, err := c.b.SaveImageFile(p)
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
// works in. It reads files on this machine: call it before the
// transaction.
func (c *call) sessionLink() (string, error) {
	if _, _, ok := sessions.Parse(c.agentSession); ok {
		return c.agentSession, nil
	}
	if isCLI(c.client) {
		return "", errors.New("当前 CLI 没有收到对话链接。请用 --deeplink 指定真实链接，或省略 --link-session。")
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
		list, err := c.b.Sessions(src)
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
	items, err := c.b.Items(it.ProjectID)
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
	Title          string   `json:"title" jsonschema:"标题：一句话说清这件事。"`
	Type           string   `json:"type,omitempty" jsonschema:"类型：improve 改进（默认）/ bug / feature 新需求。"`
	Module         string   `json:"module,omitempty" jsonschema:"模块：id 或名称。不填就是「未分类」。"`
	CreateModule   bool     `json:"createModule,omitempty" jsonschema:"模块不存在时是否新建它。默认不新建，并报错列出现有模块。"`
	Note           string   `json:"note,omitempty" jsonschema:"备注（Markdown）：背景、复现步骤、想法等。"`
	Deeplink       string   `json:"deeplink,omitempty" jsonschema:"链接：AI 对话链接、vscode:// 链接、本地文件路径或网页地址。"`
	LinkSession    bool     `json:"linkSession,omitempty" jsonschema:"为 true 时把你当前这次对话的链接写进链接（用户以后点它回到这次对话）。和 deeplink 二选一。"`
	Images         []string `json:"images,omitempty" jsonschema:"要放进备注的本机图片的完整路径（PNG、JPG、WebP、GIF、BMP，每张不超过 20 MB，最多 10 张），接在备注后面。"`
	Parent         int64    `json:"parent,omitempty" jsonschema:"放在哪条已有改进点下面，作为它的子改进点：改进点 id。"`
	ParentInBatch  int      `json:"parentInBatch,omitempty" jsonschema:"放在本次一起新建的第几条下面（从 1 数，必须在它前面）。优先于 parent。"`
	Status         string   `json:"status,omitempty" jsonschema:"初始状态，默认 todo 待办。doing / done / scheduled 需要「完全」权限，而且只在用户要求时使用；scheduled 要带 scheduledAt。"`
	ScheduledAt    string   `json:"scheduledAt,omitempty" jsonschema:"定时提醒的时间（ISO 8601 或毫秒），状态为 scheduled 时必填。"`
	Repeat         string   `json:"repeat,omitempty" jsonschema:"让定时的改进点循环，只在用户要求时用：every:2d 每 2 天、every:3h 每 3 小时（every:2h:09:00-18:00 只在这段时间）、every:1d:workdays 工作日、every:2w:1,4 每 2 周的周一和周四（1–7 是周一到周日）、every:1m:15 每月 15 号、every:1m:last 每月最后一天、every:1m:3fri 每月第 3 个周五，可以加 @09:00；后面可以空格跟 until:2027-03-01、count:10、after-done（按完成时间算）。也收 RRULE（FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH）。省略的部分取自 scheduledAt。要和 status scheduled 一起用。"`
	AllowDuplicate bool     `json:"allowDuplicate,omitempty" jsonschema:"同一个上级下已经有标题相同的未完成改进点时，默认整批拒绝（返回 duplicate）。确认是另一件事时才设为 true。"`
}

type createItemsIn struct {
	Project string      `json:"project" jsonschema:"记到哪个项目：id、名称，或项目文件夹里的路径；「杂务」表示当前组织的杂务。"`
	Org     string      `json:"org,omitempty" jsonschema:"限定项目所属组织的 id 或名称。"`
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
	// Before the transaction: the conversation's link and the pictures come
	// from files on this machine. Pictures kept for a batch that fails are
	// referred to by no note, and the hourly clean-up takes them.
	news := slices.Clone(in.Items)
	for i := range news {
		x := &news[i]
		if (x.Status != "" && x.Status != string(store.StatusTodo) || x.ScheduledAt != "" || x.Repeat != "") && !c.tier.Allows(TierFull) {
			return itemsOut{}, denied(c.tier, TierFull)
		}
		if x.LinkSession {
			if x.Deeplink != "" {
				return itemsOut{}, fmt.Errorf("第 %d 条：deeplink 和 linkSession 只能二选一", i+1)
			}
			link, err := c.sessionLink()
			if err != nil {
				return itemsOut{}, err
			}
			x.Deeplink = link
		}
		note, err := c.withImages(x.Note, x.Images)
		if err != nil {
			return itemsOut{}, fmt.Errorf("第 %d 条：%w", i+1, err)
		}
		x.Note = note
	}
	out := itemsOut{Items: []ItemView{}}
	err := c.atomic(func(c *call) error {
		w, err := load(c.b)
		if err != nil {
			return err
		}
		p, err := w.findProject(in.Project, in.Org)
		if err != nil {
			return err
		}
		if err := c.mayWrite(w, p.ID); err != nil {
			return err
		}
		batch := make([]store.BatchItem, len(news))
		for i, x := range news {
			b := store.BatchItem{NewItem: store.NewItem{ProjectID: p.ID, ParentID: x.Parent, Type: store.ItemType(x.Type),
				Title: x.Title, Note: x.Note, Deeplink: x.Deeplink, Status: store.ItemStatus(x.Status), Repeat: x.Repeat},
				Parent: x.ParentInBatch, CreateModule: x.CreateModule}
			if x.ScheduledAt != "" {
				if b.ScheduledAt, err = parseTime(x.ScheduledAt); err != nil {
					return fmt.Errorf("第 %d 条：%w", i+1, err)
				}
			}
			if x.Module != "" {
				if id, err := strconv.ParseInt(x.Module, 10, 64); err == nil {
					if _, ok := w.moduleNames(p.ID)[id]; !ok {
						return fmt.Errorf("第 %d 条：这个项目里没有 id 为 %d 的模块", i+1, id)
					}
					b.ModuleID = id
				} else {
					b.Module = x.Module
				}
			}
			batch[i] = b
		}
		existing, err := c.b.Items(p.ID)
		if err != nil {
			return err
		}
		dups, similar := findDuplicates(news, existing)
		if len(dups) > 0 {
			return c.duplicates(dups)
		}
		had := maps.Clone(w.moduleNames(p.ID))
		items, err := c.b.CreateItems(p.ID, batch)
		if err != nil {
			return err
		}
		// The modules made along with the items are the AI's too: undoing the
		// conversation takes them back after the items.
		w.modules = map[int64]map[int64]string{}
		var made []int64
		for id := range w.moduleNames(p.ID) {
			if _, ok := had[id]; !ok {
				made = append(made, id)
			}
		}
		slices.Sort(made)
		for _, id := range made {
			if err := c.record("create_module", "module", id, p.ID, 0, 0, nil, map[string]any{"name": w.moduleNames(p.ID)[id]}); err != nil {
				return err
			}
		}
		for i, it := range items {
			if err := c.record("create_items", "item", it.ID, it.ProjectID, it.UpdatedAt, 0, nil,
				map[string]any{"title": it.Title, "type": it.Type, "status": it.Status}); err != nil {
				return err
			}
			it.AIChange = &store.AIChange{Client: c.client, Action: "create_items", At: it.UpdatedAt}
			v := w.item(it, false)
			v.Similar = similar[i]
			out.Items = append(out.Items, v)
		}
		return nil
	})
	if err != nil {
		return itemsOut{}, err
	}
	return out, nil
}

// minSimilar is how many characters the shorter of two titles must have
// for one holding the other to count as alike.
const minSimilar = 6

// maxSimilar is how many alike items create_items names for a new one.
const maxSimilar = 3

// normTitle makes titles comparable: trimmed, Latin letters in lower case,
// runs of white space as one space, without the punctuation at the end.
func normTitle(title string) string {
	t := strings.ToLower(strings.Join(strings.Fields(title), " "))
	return strings.TrimRightFunc(t, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSpace(r) })
}

// findDuplicates compares the titles of a batch with those of the items of
// the project not done. The same title under the same parent, or as an
// earlier item of the batch under the same, is a duplicate unless allowed;
// one title holding the other is alike, listed by the place of the new item
// in the batch. Done items are left out: a problem may well come back.
func findDuplicates(news []newItemIn, existing []store.Item) ([]duplicateEntry, map[int][]ItemRef) {
	type key struct{ parent, title string }
	open := map[key]store.Item{}
	var undone []store.Item
	for _, it := range existing {
		if it.Status == store.StatusDone {
			continue
		}
		undone = append(undone, it)
		k := key{"item:" + strconv.FormatInt(it.ParentID, 10), normTitle(it.Title)}
		if _, ok := open[k]; !ok {
			open[k] = it
		}
	}
	var dups []duplicateEntry
	similar := map[int][]ItemRef{}
	batch := map[key]int{}
	for i, x := range news {
		title := normTitle(x.Title)
		parent := "item:" + strconv.FormatInt(x.Parent, 10)
		if x.ParentInBatch > 0 {
			parent = "batch:" + strconv.Itoa(x.ParentInBatch)
		}
		k := key{parent, title}
		if !x.AllowDuplicate && title != "" {
			if it, ok := open[k]; ok {
				dups = append(dups, duplicateEntry{Index: i + 1, Title: x.Title, Existing: itemRef(it)})
				continue
			}
			if j, ok := batch[k]; ok {
				dups = append(dups, duplicateEntry{Index: i + 1, Title: x.Title, Existing: ItemRef{Title: news[j].Title}})
				continue
			}
		}
		batch[k] = i
		for _, it := range undone {
			if len(similar[i]) < maxSimilar && alike(title, normTitle(it.Title)) {
				similar[i] = append(similar[i], itemRef(it))
			}
		}
	}
	return dups, similar
}

// alike tells whether one of two titles, other than each other, holds the
// other, the shorter long enough to mean something.
func alike(a, b string) bool {
	if a == b || a == "" || b == "" {
		return false
	}
	if utf8.RuneCountInString(a) > utf8.RuneCountInString(b) {
		a, b = b, a
	}
	return utf8.RuneCountInString(a) >= minSimilar && strings.Contains(b, a)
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
	replace := false
	switch in.NoteMode {
	case "", "append":
	case "replace":
		replace = true
		if in.ExpectedUpdatedAt == 0 {
			return itemOutOne{}, fmt.Errorf("整段替换备注时必须带 %s（先用 %s 读到最新的备注和 updatedAt）",
				c.option("expectedUpdatedAt", "expected-updated-at"), c.instruction("get_item", "item show ID --json"))
		}
		if len(in.Images) > 0 {
			return itemOutOne{}, fmt.Errorf("整段替换备注时请把图片写进 note（![](image:…)），不要用 images")
		}
	default:
		return itemOutOne{}, fmt.Errorf("noteMode 只能是 append 或 replace")
	}
	// Before the transaction: what comes from files on this machine.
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
	if len(in.Images) > 0 {
		note := ""
		if in.Note != nil {
			note = *in.Note
		}
		note, err := c.withImages(note, in.Images)
		if err != nil {
			return itemOutOne{}, err
		}
		in.Note = &note
	}
	var out itemOutOne
	err := c.atomic(func(c *call) error {
		b := c.b
		it, err := b.Item(in.ID)
		if err != nil {
			return err
		}
		if in.ExpectedUpdatedAt != 0 && it.UpdatedAt != in.ExpectedUpdatedAt {
			return conflict(b.LocalPaths(it.Note), it.UpdatedAt)
		}
		w, err := load(b)
		if err != nil {
			return err
		}
		if err := c.mayWrite(w, it.ProjectID); err != nil {
			return err
		}
		prevAt := it.UpdatedAt
		before, after := map[string]any{}, map[string]any{}
		// The notes first: with the time read, before the other fields move it.
		if in.Note != nil {
			if b.Editing("note", it.ID) {
				return editing("备注")
			}
			before["note"] = it.Note
			if it, err = b.WriteItemNote(it.ID, *in.Note, replace, in.ExpectedUpdatedAt); err != nil {
				if cf, ok := store.IsConflict(err); ok {
					return conflict(b.LocalPaths(cf.Current), cf.UpdatedAt)
				}
				return err
			}
			after["note"] = it.Note
		}
		if in.Title != nil {
			before["title"] = it.Title
			if it, err = b.SetItemTitle(it.ID, *in.Title); err != nil {
				return err
			}
			after["title"] = it.Title
		}
		if in.Type != nil {
			before["type"] = it.Type
			if it, err = b.SetItemType(it.ID, store.ItemType(*in.Type)); err != nil {
				return err
			}
			after["type"] = it.Type
		}
		if in.Module != nil {
			var module int64
			if *in.Module != "" && *in.Module != "未分类" {
				if module, err = w.moduleID(it.ProjectID, *in.Module); err != nil {
					return err
				}
			}
			before["moduleId"] = it.ModuleID
			if it, err = b.SetItemModule(it.ID, module); err != nil {
				return err
			}
			after["moduleId"] = it.ModuleID
		}
		if in.Deeplink != nil {
			before["deeplink"] = it.Deeplink
			if it, err = b.SetItemDeeplink(it.ID, *in.Deeplink); err != nil {
				return err
			}
			after["deeplink"] = it.Deeplink
		}
		if err := c.record("update_item", "item", it.ID, it.ProjectID, it.UpdatedAt, prevAt, before, after); err != nil {
			return err
		}
		it.AIChange = &store.AIChange{Client: c.client, Action: "update_item", At: it.UpdatedAt}
		out.Item = w.item(it, false)
		return nil
	})
	if err != nil {
		return itemOutOne{}, err
	}
	return out, nil
}

// ---- set_item_status ----

type setStatusIn struct {
	IDs         []int64 `json:"ids" jsonschema:"改进点的 id，一次最多 50 条。"`
	Status      string  `json:"status" jsonschema:"todo 待办 / doing 进行中 / done 完成 / scheduled 定时（必须带 scheduledAt）/ reopen 重新打开（回到完成前的状态）。只在用户要求时改状态。"`
	ScheduledAt string  `json:"scheduledAt,omitempty" jsonschema:"定时提醒的时间（ISO 8601 或毫秒），status 为 scheduled 时必填。到点只提醒，不会自动开始。"`
	Repeat      string  `json:"repeat,omitempty" jsonschema:"和 scheduled 一起用，只在用户要求时设：every:2d 每 2 天、every:3h 每 3 小时（every:2h:09:00-18:00 只在这段时间）、every:1d:workdays 工作日、every:2w:1,4 每 2 周的周一和周四（1–7 是周一到周日）、every:1m:15 每月 15 号、every:1m:last 每月最后一天、every:1m:3fri 每月第 3 个周五，可以加 @09:00；后面可以空格跟 until:2027-03-01、count:10、after-done（按完成时间算）。也收 RRULE（FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH）。省略的部分取自 scheduledAt；off 取消循环。不填时保留原来的循环。"`
}

type failure struct {
	ID    int64  `json:"id"`
	Error string `json:"error"`
}

type setStatusOut struct {
	Items  []ItemView `json:"items"`
	Failed []failure  `json:"failed,omitempty"`
	// Rounds tell, of the recurring items marked done, that they finished
	// their round and when the next is.
	Rounds []string `json:"rounds,omitempty"`
}

func setItemStatus(_ context.Context, c *call, in setStatusIn) (setStatusOut, error) {
	ids, err := checkIDs(in.IDs)
	if err != nil {
		return setStatusOut{}, err
	}
	var at int64
	if in.Repeat != "" && in.Status != "scheduled" {
		return setStatusOut{}, fmt.Errorf("repeat 只能和 status scheduled 一起用")
	}
	switch in.Status {
	case "todo", "doing", "done", statusReopen:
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
	out := setStatusOut{Items: []ItemView{}}
	// Each item in a transaction of its own: one that fails leaves the
	// others changed, each with its record.
	for _, id := range ids {
		var (
			view      ItemView
			roundNote string
		)
		err := c.atomic(func(c *call) error {
			b := c.b
			was, err := b.Item(id)
			if err != nil {
				return err
			}
			w, err := load(b)
			if err != nil {
				return err
			}
			if err := c.mayWrite(w, was.ProjectID); err != nil {
				return err
			}
			var it store.Item
			switch in.Status {
			case statusReopen:
				it, err = b.ReopenItem(id)
			case "scheduled":
				if in.Repeat == "" {
					it, err = b.ScheduleItem(id, at)
				} else {
					it, err = b.ScheduleItemRepeat(id, at, in.Repeat)
				}
			default:
				it, err = b.SetItemStatus(id, store.ItemStatus(in.Status))
			}
			if err != nil {
				return err
			}
			after := map[string]any{"status": it.Status, "scheduledAt": it.ScheduledAt, "repeat": it.Repeat}
			round := in.Status == string(store.StatusDone) && was.Repeat != "" && was.Status != store.StatusDone
			if round {
				after["round"] = true
			}
			if err := c.record("set_item_status", "item", it.ID, it.ProjectID, it.UpdatedAt, was.UpdatedAt,
				map[string]any{"status": was.Status, "scheduledAt": was.ScheduledAt, "startedAt": was.StartedAt, "doneAt": was.DoneAt, "doneWith": was.DoneWith, "repeat": was.Repeat},
				after); err != nil {
				return err
			}
			switch {
			case round && it.Status == store.StatusDone:
				roundNote = fmt.Sprintf("#%d 是循环的改进点（%s）：这是最后一轮，循环结束，已标为完成。", it.ID, store.RepeatLabel(it.Repeat))
			case round:
				roundNote = fmt.Sprintf("#%d 是循环的改进点（%s）：已完成这一轮，回到定时，下次 %s。要结束循环，改为 todo 或用 repeat off 重新定时。",
					it.ID, store.RepeatLabel(it.Repeat), time.UnixMilli(it.ScheduledAt).Format("2006-01-02 15:04"))
			}
			it.AIChange = &store.AIChange{Client: c.client, Action: "set_item_status", At: it.UpdatedAt}
			view = w.item(it, false)
			return nil
		})
		if err != nil {
			if len(ids) == 1 {
				// Preserve structured permission and conflict details for a
				// single change. There are no other results to aggregate.
				return out, err
			}
			out.Failed = append(out.Failed, failure{ID: id, Error: err.Error()})
			continue
		}
		out.Items = append(out.Items, view)
		if roundNote != "" {
			out.Rounds = append(out.Rounds, roundNote)
		}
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
	Org               string  `json:"org,omitempty" jsonschema:"限定项目所属组织的 id 或名称。"`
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
			return projectOutOne{}, fmt.Errorf("整段替换项目说明时必须带 %s（先用 %s 读到最新的说明和 updatedAt）",
				c.option("expectedUpdatedAt", "expected-updated-at"), c.instruction("get_project", "project show 项目 --json"))
		}
	default:
		return projectOutOne{}, fmt.Errorf("descriptionMode 只能是 append 或 replace")
	}
	if in.Stage != "" {
		if _, ok := stageLabels[store.ProjectStage(in.Stage)]; !ok {
			return projectOutOne{}, fmt.Errorf("未知的阶段：%s", in.Stage)
		}
	}
	var out projectOutOne
	err := c.atomic(func(c *call) error {
		b := c.b
		w, err := load(b)
		if err != nil {
			return err
		}
		p, err := w.findProject(in.Project, in.Org)
		if err != nil {
			return err
		}
		if err := c.mayWrite(w, p.ID); err != nil {
			return err
		}
		if in.ExpectedUpdatedAt != 0 && p.UpdatedAt != in.ExpectedUpdatedAt {
			return conflict(b.LocalPaths(p.Description), p.UpdatedAt)
		}
		prevAt := p.UpdatedAt
		before, after := map[string]any{}, map[string]any{}
		if in.Description != nil {
			if b.Editing("description", p.ID) {
				return editing("项目说明")
			}
			before["description"] = p.Description
			if p, err = b.WriteProjectDescription(p.ID, *in.Description, replace, in.ExpectedUpdatedAt); err != nil {
				if cf, ok := store.IsConflict(err); ok {
					return conflict(b.LocalPaths(cf.Current), cf.UpdatedAt)
				}
				return err
			}
			after["description"] = p.Description
		}
		if in.Stage != "" && store.ProjectStage(in.Stage) != p.Stage {
			before["stage"], before["stageAt"] = p.Stage, p.StageAt
			if p, err = b.SetProjectStage(p.ID, store.ProjectStage(in.Stage)); err != nil {
				return err
			}
			after["stage"], after["stageAt"] = p.Stage, p.StageAt
		}
		if in.Name != "" {
			before["name"] = p.Name
			if p, err = b.RenameProject(p.ID, in.Name); err != nil {
				return err
			}
			after["name"] = p.Name
		}
		if err := c.record("update_project", "project", p.ID, p.ID, p.UpdatedAt, prevAt, before, after); err != nil {
			return err
		}
		p.AIChange = &store.AIChange{Client: c.client, Action: "update_project", At: p.UpdatedAt}
		out = projectOutOne{Project: w.project(p), Description: b.LocalPaths(p.Description)}
		return nil
	})
	if err != nil {
		return projectOutOne{}, err
	}
	return out, nil
}

// ---- create_module ----

type createModuleIn struct {
	Project string `json:"project" jsonschema:"项目：id、名称，或项目文件夹里的路径；「杂务」表示当前组织的杂务。"`
	Org     string `json:"org,omitempty" jsonschema:"限定项目所属组织的 id 或名称。"`
	Name    string `json:"name" jsonschema:"模块名称，比如「武器系统」「UI」。"`
}

type createModuleOut struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Existed is set when the project had the module already.
	Existed bool `json:"existed,omitempty"`
}

func createModule(_ context.Context, c *call, in createModuleIn) (createModuleOut, error) {
	var out createModuleOut
	err := c.atomic(func(c *call) error {
		w, err := load(c.b)
		if err != nil {
			return err
		}
		p, err := w.findProject(in.Project, in.Org)
		if err != nil {
			return err
		}
		if err := c.mayWrite(w, p.ID); err != nil {
			return err
		}
		name := strings.TrimSpace(in.Name)
		for id, n := range w.moduleNames(p.ID) {
			if strings.EqualFold(n, name) {
				out = createModuleOut{ID: id, Name: n, Existed: true}
				return nil
			}
		}
		m, err := c.b.CreateModule(p.ID, name)
		if err != nil {
			return err
		}
		out = createModuleOut{ID: m.ID, Name: m.Name}
		return c.record("create_module", "module", m.ID, p.ID, 0, 0, nil, map[string]any{"name": m.Name})
	})
	if err != nil {
		return createModuleOut{}, err
	}
	return out, nil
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
	var out linkOut
	err := c.atomic(func(c *call) error {
		b := c.b
		from, err := b.Item(in.Before)
		if err != nil {
			return err
		}
		to, err := b.Item(in.After)
		if err != nil {
			return err
		}
		w, err := load(b)
		if err != nil {
			return err
		}
		if err := c.mayWrite(w, to.ProjectID, from.ProjectID); err != nil {
			return err
		}
		if in.Remove {
			if err := b.RemoveDep(from.ID, to.ID); err != nil {
				return err
			}
		} else if _, err := b.AddDep(from.ID, to.ID); err != nil {
			return err
		}
		action := map[bool]string{false: "add", true: "remove"}[in.Remove]
		out = linkOut{Before: itemRef(from), After: itemRef(to), Linked: !in.Remove}
		return c.record("link_items", "dep", to.ID, to.ProjectID, 0, 0, nil,
			map[string]any{"before": from.ID, "after": to.ID, "change": action, "beforeTitle": from.Title, "title": to.Title})
	})
	if err != nil {
		return linkOut{}, err
	}
	return out, nil
}

// ---- move_items ----

type moveIn struct {
	IDs     []int64 `json:"ids" jsonschema:"要移动的改进点 id（带着它们的子改进点一起移动），一次最多 50 条。"`
	Project string  `json:"project,omitempty" jsonschema:"移到另一个项目（放在顶层、未分类）：id、名称或路径。和 anchor 二选一。"`
	Org     string  `json:"org,omitempty" jsonschema:"限定目标项目所属组织的 id 或名称。"`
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
	place := store.Place(in.Place)
	if in.Project == "" && place != store.PlaceBefore && place != store.PlaceAfter && place != store.PlaceInside {
		return itemsOut{}, fmt.Errorf("place 只能是 before、after 或 inside")
	}
	out := itemsOut{Items: []ItemView{}}
	// The whole batch in one transaction: one that cannot move, none moves.
	err = c.atomic(func(c *call) error {
		w, err := load(c.b)
		if err != nil {
			return err
		}
		if in.Project != "" {
			return c.moveToProject(w, ids, in, &out)
		}
		return c.moveBeside(w, ids, in.Anchor, place, &out)
	})
	if err != nil {
		return itemsOut{}, err
	}
	return out, nil
}

// moveToProject moves the items ids to the project in.Project names.
func (c *call) moveToProject(w *world, ids []int64, in moveIn, out *itemsOut) error {
	b := c.b
	p, err := w.findProject(in.Project, in.Org)
	if err != nil {
		return err
	}
	was := map[int64]store.Item{}
	spots := map[int64]map[string]any{}
	projects := []int64{p.ID}
	for _, id := range ids {
		it, err := b.Item(id)
		if err != nil {
			return fmt.Errorf("%d：%w", id, err)
		}
		was[id], spots[id] = it, c.spot(it)
		projects = append(projects, it.ProjectID)
	}
	if err := c.mayWrite(w, projects...); err != nil {
		return err
	}
	items, err := b.MoveItemsToProject(ids, p.ID)
	if err != nil {
		return err
	}
	for _, it := range items {
		// Those under another of ids went along with it: undoing its move brings them back.
		if was[it.ID].ProjectID != it.ProjectID && it.ParentID == 0 {
			if err := c.record("move_items", "item", it.ID, it.ProjectID, 0, was[it.ID].UpdatedAt, spots[it.ID],
				map[string]any{"projectId": it.ProjectID, "parentId": it.ParentID, "title": it.Title}); err != nil {
				return err
			}
		}
		out.Items = append(out.Items, w.item(it, true))
	}
	return nil
}

// moveBeside moves the items ids, in their order, before, after or inside
// the item anchor.
func (c *call) moveBeside(w *world, ids []int64, anchor int64, place store.Place, out *itemsOut) error {
	b := c.b
	a, err := b.Item(anchor)
	if err != nil {
		return fmt.Errorf("anchor %d：%w", anchor, err)
	}
	order := slices.Clone(ids)
	if place == store.PlaceAfter {
		// One after another right after the anchor would come out reversed.
		slices.Reverse(order)
	}
	for _, id := range order {
		// Where each was right before it moved: undone the last first, each
		// finds the items around it as they were.
		was, err := b.Item(id)
		if err != nil {
			return fmt.Errorf("移动 %d：%w", id, err)
		}
		if err := c.mayWrite(w, was.ProjectID, a.ProjectID); err != nil {
			return err
		}
		spot := c.spot(was)
		if err := b.MoveItem(id, anchor, place); err != nil {
			return fmt.Errorf("移动 %d：%w", id, err)
		}
		it, err := b.Item(id)
		if err != nil {
			return err
		}
		if err := c.record("move_items", "item", it.ID, it.ProjectID, 0, was.UpdatedAt, spot,
			map[string]any{"projectId": it.ProjectID, "parentId": it.ParentID, "anchor": anchor, "place": place, "title": it.Title}); err != nil {
			return err
		}
	}
	for _, id := range ids {
		it, err := b.Item(id)
		if err != nil {
			return err
		}
		out.Items = append(out.Items, w.item(it, false))
	}
	return nil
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
	var out trashOut
	err = c.atomic(func(c *call) error {
		b := c.b
		w, err := load(b)
		if err != nil {
			return err
		}
		var was []store.Item
		for _, id := range ids {
			it, err := b.Item(id)
			if err != nil {
				return fmt.Errorf("%d：%w", id, err)
			}
			if err := c.mayWrite(w, it.ProjectID); err != nil {
				return err
			}
			was = append(was, it)
		}
		batch, err := b.TrashItems(ids)
		if err != nil {
			return err
		}
		for _, it := range was {
			if err := c.record("trash_items", "item", it.ID, it.ProjectID, 0, 0,
				map[string]any{"title": it.Title, "status": it.Status}, map[string]any{"batch": batch}); err != nil {
				return err
			}
		}
		out = trashOut{Batch: batch, Trashed: len(was), Note: "已移进回收站，用户可以在 Vibe Atlas 的回收站里恢复。"}
		return nil
	})
	if err != nil {
		return trashOut{}, err
	}
	return out, nil
}

func writeTools(s *Service) []tool {
	return []tool{
		addTool(s, &sdk.Tool{Name: "create_items", Annotations: writes("记改进点", false, false),
			Description: "把一件或几件要做的事记成改进点（改进 / bug / 新需求），可以带备注、模块、子改进点。一条改进点就是一件可以单独交给 AI 做完的事。" +
				"记之前先用 search 看有没有：同一个上级下已有标题相同的未完成条目时，整批拒绝（duplicate）；标题相近的照常新建，返回里的 similar 列出相近的，请告诉用户。"}, createItems),
		addTool(s, &sdk.Tool{Name: "update_item", Annotations: writes("改改进点", false, false),
			Description: "改一条改进点的标题、类型、模块、链接或备注。备注默认追加；整段替换时必须带 expectedUpdatedAt。用户正在编辑这条备注时会被拒绝。一次调用里有一项改不了，就一项都不改。"}, updateItem),
		addTool(s, &sdk.Tool{Name: "set_item_status", Annotations: writes("改状态", false, true),
			Description: "改改进点的状态：开始（doing）、完成（done）、退回待办（todo）、定时（scheduled）或重新打开（reopen）。进度由用户掌控：只在用户明确要求时使用。完成一条时，它下面没做完的子改进点会一起完成。每条分开改：改不了的列在 failed 里，其余照常。"}, setItemStatus),
		addTool(s, &sdk.Tool{Name: "update_project", Annotations: writes("改项目", false, false),
			Description: "改项目说明（默认追加）、阶段或名称。阶段和名称需要「完全」权限，只在用户要求时改。一次调用里有一项改不了，就一项都不改。"}, updateProject),
		addTool(s, &sdk.Tool{Name: "create_module", Annotations: writes("新建模块", false, true),
			Description: "在项目里新建一个模块（比如武器系统、UI）。已有同名模块时直接返回它。"}, createModule),
		addTool(s, &sdk.Tool{Name: "link_items", Annotations: writes("设置前置", false, true),
			Description: "设置或去掉两条改进点的先后关系：before 是前置（先做），after 是后续（等前置做完）。只用来提示顺序，不会改状态。子改进点是拆分，前置是先后，两者不同。"}, linkItems),
		addTool(s, &sdk.Tool{Name: "move_items", Annotations: writes("移动改进点", false, false),
			Description: "移动改进点：移到另一个项目（project），或在同一个项目里放到某条的前面、后面或里面（anchor + place）。子改进点跟着走。整批一起：有一条不能移，就一条都不动。"}, moveItems),
		addTool(s, &sdk.Tool{Name: "trash_items", Annotations: writes("移进回收站", true, false),
			Description: "把改进点移进回收站（用户可以恢复）。只在用户要求删除时使用，不要为了「整理」删除用户的记录。"}, trashItems),
	}
}
