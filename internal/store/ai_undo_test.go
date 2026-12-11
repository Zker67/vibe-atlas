package store

import (
	"strings"
	"testing"
	"time"
)

// recordItem keeps a change to the item as the MCP tools do.
func recordItem(t *testing.T, s *Store, action, session string, it Item, prevAt int64, before, after map[string]any) int64 {
	t.Helper()
	if err := s.RecordAIChange(AIChangeDraft{At: it.UpdatedAt, PrevAt: prevAt, Client: "claude-code", Session: session,
		Action: action, Target: "item", TargetID: it.ID, ProjectID: it.ProjectID, Before: before, After: after}); err != nil {
		t.Fatal(err)
	}
	list := must(s.AIChanges(AIChangeFilter{Limit: 1}))
	return list[0].ID
}

func TestUndoAIChangesInTurn(t *testing.T) {
	s, _ := newStore(t)
	tick := time.UnixMilli(10_000)
	s.SetClock(func() time.Time { tick = tick.Add(time.Millisecond); return tick })
	p := must(s.CreateProject("规则恐怖"))
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "切枪卡顿", Note: "原备注"}))
	at0 := it.UpdatedAt

	// Two changes in one session, the second on top of the first.
	it1 := must(s.WriteItemNote(it.ID, "AI 第一次", false, 0))
	first := recordItem(t, s, "update_item", "s1", it1, at0, map[string]any{"note": "原备注"}, map[string]any{"note": it1.Note})
	it2 := must(s.SetItemTitle(it.ID, "切枪卡一帧"))
	second := recordItem(t, s, "update_item", "s1", it2, it1.UpdatedAt, map[string]any{"title": "切枪卡顿"}, map[string]any{"title": "切枪卡一帧"})

	// The first alone: the second changed the item since.
	res := must(s.UndoAIChanges([]int64{first}, false))
	if len(res.Conflicts) != 1 || len(res.Undone) != 0 {
		t.Fatalf("undo first alone = %+v", res)
	}
	if got := must(s.Item(it.ID)); got.Note != it1.Note {
		t.Fatalf("a conflict changed the note: %q", got.Note)
	}

	// The whole session: the last first, each finding the item as it left it.
	ids := must(s.SessionChanges("s1"))
	res = must(s.UndoAIChanges(ids, false))
	if len(res.Undone) != 2 || len(res.Conflicts) != 0 || len(res.Projects) != 1 || res.Projects[0] != p.ID {
		t.Fatalf("undo session = %+v", res)
	}
	got := must(s.Item(it.ID))
	if got.Note != "原备注" || got.Title != "切枪卡顿" || got.UpdatedAt != at0 || got.AIChange != nil {
		t.Fatalf("after undo = %+v", got)
	}
	if ids := must(s.SessionChanges("s1")); len(ids) != 0 {
		t.Fatalf("left in session = %v", ids)
	}
	res = must(s.UndoAIChanges([]int64{second}, false))
	if len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0].Reason, "撤回过") {
		t.Fatalf("undo twice = %+v", res)
	}
	if _, err := s.SessionChanges(""); err == nil {
		t.Fatal("undid the changes of no session")
	}
	if _, err := s.UndoAIChanges(nil, false); err == nil {
		t.Fatal("undid nothing without saying so")
	}
}

func TestUndoAIChangeForced(t *testing.T) {
	s, _ := newStore(t)
	tick := time.UnixMilli(10_000)
	s.SetClock(func() time.Time { tick = tick.Add(time.Millisecond); return tick })
	p := must(s.CreateProject("规则恐怖"))
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "切枪卡顿"}))
	ai := must(s.WriteItemNote(it.ID, "AI 写的", false, 0))
	id := recordItem(t, s, "update_item", "s1", ai, it.UpdatedAt, map[string]any{"note": ""}, map[string]any{"note": "AI 写的"})
	user := must(s.SetItemTitle(it.ID, "用户改的标题"))

	res := must(s.UndoAIChanges([]int64{id}, true))
	if len(res.Undone) != 1 || len(res.Conflicts) != 1 {
		t.Fatalf("forced = %+v", res)
	}
	got := must(s.Item(it.ID))
	// The note goes back; what the user changed since stays, and the item
	// counts as changed now.
	if got.Note != "" || got.Title != "用户改的标题" || got.UpdatedAt <= user.UpdatedAt {
		t.Fatalf("after forced undo = %+v", got)
	}
}

func TestUndoAIChangeKeepsPictures(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("规则恐怖"))
	it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: "切枪卡顿", Note: "![](image:0123456789abcdef.png)"}))
	ai := must(s.WriteItemNote(it.ID, "重写", true, it.UpdatedAt))
	recordItem(t, s, "update_item", "s1", ai, it.UpdatedAt, map[string]any{"note": it.Note}, map[string]any{"note": ai.Note})
	// The note no longer shows the picture; undoing the change brings it back.
	texts := must(s.TextsWith("image:0123456789abcdef.png"))
	if len(texts) != 1 {
		t.Fatalf("texts with the picture = %q", texts)
	}
}
