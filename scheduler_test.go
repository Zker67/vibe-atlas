package main

import (
	"testing"

	"github.com/Zker67/vibe-atlas/internal/store"
)

func TestFormatDueNotificationsSingleAndBatch(t *testing.T) {
	one := []store.DueItem{
		{Item: store.Item{ID: 42, Title: "更新依赖"}, ProjectName: "vibe-atlas"},
	}
	got := formatDueNotifications(one)
	if len(got) != 1 || got[0].ID != "item-due-42" || got[0].Subtitle != "vibe-atlas" || got[0].Body != "更新依赖" {
		t.Fatalf("single = %+v", got)
	}

	many := []store.DueItem{
		{Item: store.Item{ID: 1, Title: "第一条"}, ProjectName: "A"},
		{Item: store.Item{ID: 2, Title: "第二条"}, ProjectName: "A"},
		{Item: store.Item{ID: 3, Title: "第三条"}, ProjectName: "B"},
		{Item: store.Item{ID: 4, Title: "第四条"}, ProjectName: "B"},
	}
	got = formatDueNotifications(many)
	if len(got) != 1 || got[0].ID != notifBatchID {
		t.Fatalf("batch = %+v", got)
	}
}

func TestSchedulerResolveClick(t *testing.T) {
	s := newScheduler(nil)
	if target, ok := s.resolveClick(notifBatchID); !ok || !target.BoardScheduled {
		t.Fatalf("batch click = %+v, %v", target, ok)
	}
	if target, ok := s.resolveClick("item-due-15"); !ok || target.ItemID != 15 {
		t.Fatalf("item click = %+v, %v", target, ok)
	}
	if _, ok := s.resolveClick("other-notification"); ok {
		t.Fatal("unrelated notification should be ignored")
	}
}
