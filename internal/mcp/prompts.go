package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zker67/vibe-atlas/internal/store"
)

// The prompts, which AI apps such as Claude Code offer as slash commands
// (/vibe-atlas:start_next).
const (
	promptStartNext = "start_next"
	promptWrapUp    = "wrap_up"
)

// maxReady is how many items to start start_next lists at most.
const maxReady = 30

// setPrompts offers the prompts while AI apps may connect at all.
func (s *Service) setPrompts(t Tier) {
	s.server.RemovePrompts(promptStartNext, promptWrapUp)
	if t == TierOff {
		return
	}
	s.server.AddPrompt(&sdk.Prompt{
		Name:  promptStartNext,
		Title: "开始下一条",
		Description: "从 Vibe Atlas 里挑下一条要做的改进点：列出进行中和可以开始的，让用户选定，" +
			"再把它标为进行中并整理成可以直接开工的提示词。",
		Arguments: []*sdk.PromptArgument{{Name: "project", Title: "项目",
			Description: "项目 id、名称或文件夹路径；不填就用当前文件夹对应的项目，再不行用 Vibe Atlas 里打开的项目。"}},
	}, func(_ context.Context, req *sdk.GetPromptRequest) (*sdk.GetPromptResult, error) {
		c := s.newCall(req.Session, header(req.Extra), s.Tier())
		text, err := startNext(c, req.Params.Arguments["project"])
		if err != nil {
			return nil, err
		}
		return promptResult("开始下一条", text), nil
	})
	s.server.AddPrompt(&sdk.Prompt{
		Name:  promptWrapUp,
		Title: "收尾本次会话",
		Description: "汇总这次对话通过 Vibe Atlas 改了哪些改进点，问用户哪些可以标为完成，" +
			"把遗留问题记成新的改进点。",
	}, func(_ context.Context, req *sdk.GetPromptRequest) (*sdk.GetPromptResult, error) {
		c := s.newCall(req.Session, header(req.Extra), s.Tier())
		text, err := wrapUp(c)
		if err != nil {
			return nil, err
		}
		return promptResult("收尾本次会话", text), nil
	})
}

func promptResult(description, text string) *sdk.GetPromptResult {
	return &sdk.GetPromptResult{Description: description,
		Messages: []*sdk.PromptMessage{{Role: "user", Content: &sdk.TextContent{Text: text}}}}
}

// line writes an item as a line of a list.
func line(v ItemView) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- #%d %s（%s", v.ID, v.Title, v.TypeLabel)
	if v.Module != "" {
		b.WriteString("，" + v.Module)
	}
	if v.Where != "" {
		b.WriteString("，" + v.Where)
	}
	b.WriteString("）")
	if v.HasNote {
		b.WriteString(" [有备注]")
	}
	return b.String()
}

// promptProject is the project start_next is about: the one named, else
// the one of the folder the AI app works in, else the one open in the app.
func promptProject(c *call, w *world, ref string) (store.Project, error) {
	if ref != "" {
		return w.findProject(ref, "")
	}
	if c.cwd != "" {
		if p, ok := w.projectAt(c.cwd); ok {
			return p, nil
		}
	}
	if p, ok := w.byID[c.s.b.CurrentProjectID()]; ok {
		return p, nil
	}
	return store.Project{}, fmt.Errorf("不知道是哪个项目：请带上 project 参数（项目名称或 id）")
}

func startNext(c *call, ref string) (string, error) {
	b := c.s.b
	w, err := load(b)
	if err != nil {
		return "", err
	}
	p, err := promptProject(c, w, ref)
	if err != nil {
		return "", err
	}
	items, err := b.Items(p.ID)
	if err != nil {
		return "", err
	}
	deps, err := b.Deps(p.ID)
	if err != nil {
		return "", err
	}
	status := map[int64]store.ItemStatus{}
	for _, it := range items {
		status[it.ID] = it.Status
	}
	waiting := map[int64]bool{}
	for _, d := range deps {
		if status[d.FromID] != store.StatusDone {
			waiting[d.ToID] = true
		}
	}
	var doing, ready []string
	more := 0
	for _, x := range treeOrder(items) {
		it := x.item
		switch {
		case it.Status == store.StatusDoing:
			doing = append(doing, line(w.item(it, false)))
		case it.Status == store.StatusTodo && !waiting[it.ID]:
			if len(ready) < maxReady {
				ready = append(ready, line(w.item(it, false)))
			} else {
				more++
			}
		}
	}
	var t strings.Builder
	fmt.Fprintf(&t, "我想在项目「%s」里开始下一条改进点。下面是 Vibe Atlas 里的现状（%s）。\n\n", p.Name, time.Now().Format("2006-01-02 15:04"))
	t.WriteString("进行中：\n")
	writeList(&t, doing, "（没有）")
	t.WriteString("\n可以开始的（待办，前置都已完成；按队列顺序）：\n")
	writeList(&t, ready, "（没有）")
	if more > 0 {
		fmt.Fprintf(&t, "……另外还有 %d 条，可以用 list_items 查看。\n", more)
	}
	t.WriteString("\n请这样做：\n")
	t.WriteString("1. 从可以开始的里挑出两三条最值得先做的，每条用一句话说理由，等我选定；不要替我决定。\n")
	if c.tier.Allows(TierFull) {
		t.WriteString("2. 我选定后，用 set_item_status 把它标为进行中（doing）。\n")
	} else {
		t.WriteString("2. 我选定后，提醒我在 Vibe Atlas 里把它标为进行中（现在的权限不能改状态）。\n")
	}
	t.WriteString("3. 用 get_item 读它的备注，整理成可以直接开工的提示词给我看，确认后开始做。\n")
	if c.tier.Allows(TierEdit) {
		t.WriteString("4. 开始做时，用 update_item 的 linkSession 把这次对话链接到这条，方便我以后回到这里。\n")
	}
	return t.String(), nil
}

func writeList(t *strings.Builder, lines []string, none string) {
	if len(lines) == 0 {
		t.WriteString(none + "\n")
		return
	}
	for _, l := range lines {
		t.WriteString(l + "\n")
	}
}

func wrapUp(c *call) (string, error) {
	b := c.s.b
	w, err := load(b)
	if err != nil {
		return "", err
	}
	changes, err := b.AIChanges(store.AIChangeFilter{Session: c.session})
	if err != nil {
		return "", err
	}
	var t strings.Builder
	t.WriteString("我想收尾这次对话。")
	if len(changes) == 0 {
		t.WriteString("这次对话还没有通过 Vibe Atlas 改过什么。\n")
	} else {
		t.WriteString("这次对话通过 Vibe Atlas 做了这些改动（从早到晚）：\n")
		for i := len(changes) - 1; i >= 0; i-- {
			e := changes[i]
			fmt.Fprintf(&t, "- %s %s", time.UnixMilli(e.At).Format("15:04"), Describe(e))
			if e.Target == "item" || e.Target == "dep" {
				fmt.Fprintf(&t, "（#%d）", e.TargetID)
			}
			if e.UndoneAt != 0 {
				t.WriteString(" [用户已撤回]")
			}
			t.WriteString("\n")
		}
	}
	all, err := b.AllItems()
	if err != nil {
		return "", err
	}
	var doing []string
	for _, it := range all {
		if it.Status == store.StatusDoing {
			doing = append(doing, line(w.item(it, true)))
		}
	}
	t.WriteString("\n现在进行中的：\n")
	writeList(&t, doing, "（没有）")
	t.WriteString("\n请这样做：\n")
	t.WriteString("1. 用几句话汇总这次对话做成了什么、还差什么。\n")
	if c.tier.Allows(TierFull) {
		t.WriteString("2. 问我上面进行中的哪些可以标为完成，我确认后用 set_item_status 标为 done；没确认的不要改。\n")
	} else {
		t.WriteString("2. 列出你认为可以标为完成的，提醒我在 Vibe Atlas 里自己标（现在的权限不能改状态）。\n")
	}
	if c.tier.Allows(TierEdit) {
		t.WriteString("3. 把还没解决的问题、做的过程中发现的新问题列给我，我同意后用 create_items 记成改进点（放进对应的项目和模块）。\n")
		t.WriteString("4. 有值得留下的结论（原因、做法、注意事项），用 update_item 追加到相关改进点的备注。\n")
	} else {
		t.WriteString("3. 把还没解决的问题和新发现的问题列给我，我自己记进 Vibe Atlas（现在的权限不能记）。\n")
	}
	return t.String(), nil
}
