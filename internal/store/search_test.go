package store

import (
	"fmt"
	"strings"
	"testing"
)

// TestAllItems: the items of every organization's projects, doing first,
// then to do, then done; no notes; none of the trash.
func TestAllItems(t *testing.T) {
	s, _ := newStore(t)
	a := must(s.CreateProject("规则恐怖"))
	work := must(s.CreateOrg(OrgDraft{Name: "IndieArk"}))
	b := must(s.AddProject(ProjectDraft{Name: "后台", OrgID: work.ID}, ""))

	todo := must(s.CreateItem(NewItem{ProjectID: a.ID, Title: "待办"}))
	must(s.SetItemNote(todo.ID, "很长的备注"))
	must(s.SetItemStatus(must(s.CreateItem(NewItem{ProjectID: b.ID, Title: "完成"})).ID, StatusDone))
	must(s.SetItemStatus(must(s.CreateItem(NewItem{ProjectID: b.ID, Title: "进行中"})).ID, StatusDoing))
	gone := must(s.CreateItem(NewItem{ProjectID: a.ID, Title: "删掉的"}))
	must(s.TrashItems([]int64{gone.ID}))

	got := must(s.AllItems())
	if titles(got) != "进行中,待办,完成" {
		t.Fatalf("items = %s", titles(got))
	}
	for _, it := range got {
		if it.Note != "" {
			t.Fatalf("a note came along: %+v", it)
		}
	}
}

// TestSearchNotes: every word must be in the note, ASCII in either case,
// across organizations; the latest changed first; a snippet around the
// first word, on one line, cut with …; none of the trash; no words, none.
func TestSearchNotes(t *testing.T) {
	s, _ := newStore(t)
	a := must(s.CreateProject("规则恐怖"))
	work := must(s.CreateOrg(OrgDraft{Name: "IndieArk"}))
	b := must(s.AddProject(ProjectDraft{Name: "后台", OrgID: work.ID}, ""))

	note := func(project int64, title, text string) Item {
		it := must(s.CreateItem(NewItem{ProjectID: project, Title: title}))
		return must(s.SetItemNote(it.ID, text))
	}
	first := note(a.ID, "一", "接入 SeeDream 的透明图层\n\n顺便看看   图层拆分")
	second := note(b.ID, "二", "seedream 价格表")
	note(a.ID, "三", "和这次无关")
	note(a.ID, "四", "")
	gone := note(a.ID, "五", "SeeDream 删掉的")
	must(s.TrashItems([]int64{gone.ID}))

	ids := func(hits []NoteHit) string {
		out := make([]string, len(hits))
		for i, h := range hits {
			out[i] = fmt.Sprint(h.ItemID)
		}
		return strings.Join(out, ",")
	}

	got := must(s.SearchNotes("SEEDREAM"))
	if ids(got) != fmt.Sprintf("%d,%d", second.ID, first.ID) {
		t.Fatalf("seedream = %+v", got)
	}
	if got[1].Snippet != "接入 SeeDream 的透明图层 顺便看看 图层拆分" {
		t.Fatalf("snippet = %q", got[1].Snippet)
	}
	if both := must(s.SearchNotes("  seedream   图层 ")); ids(both) != fmt.Sprint(first.ID) {
		t.Fatalf("two words = %+v", both)
	}
	if none := must(s.SearchNotes("seedream 不存在")); len(none) != 0 {
		t.Fatalf("a word missing = %+v", none)
	}
	if none := must(s.SearchNotes("   ")); len(none) != 0 {
		t.Fatalf("no words = %+v", none)
	}

	long := note(a.ID, "长", strings.Repeat("前", 40)+"关键字"+strings.Repeat("后", 40))
	hit := must(s.SearchNotes("关键字"))
	if len(hit) != 1 || hit[0].ItemID != long.ID {
		t.Fatalf("long = %+v", hit)
	}
	want := "…" + strings.Repeat("前", snippetAround) + "关键字" + strings.Repeat("后", snippetAround) + "…"
	if hit[0].Snippet != want {
		t.Fatalf("long snippet = %q", hit[0].Snippet)
	}
}

// TestSearchNotesLimit: at most noteHitsMax items.
func TestSearchNotesLimit(t *testing.T) {
	s, _ := newStore(t)
	p := must(s.CreateProject("多"))
	for i := range noteHitsMax + 5 {
		it := must(s.CreateItem(NewItem{ProjectID: p.ID, Title: fmt.Sprint("条", i)}))
		must(s.SetItemNote(it.ID, "共同的词"))
	}
	if got := must(s.SearchNotes("共同")); len(got) != noteHitsMax {
		t.Fatalf("hits = %d", len(got))
	}
}
