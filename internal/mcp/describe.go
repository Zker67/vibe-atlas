package mcp

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Zker67/vibe-atlas/internal/store"
)

// maxDescribedTitle is how many characters of a title Describe quotes.
const maxDescribedTitle = 40

func quote(s string) string {
	if utf8.RuneCountInString(s) > maxDescribedTitle {
		s = string([]rune(s)[:maxDescribedTitle]) + "…"
	}
	return "「" + s + "」"
}

// itemFieldLabels names the fields update_item changes.
var itemFieldLabels = []struct{ key, label string }{
	{"title", "标题"}, {"type", "类型"}, {"moduleId", "模块"}, {"deeplink", "链接"}, {"note", "备注"},
}

// Describe says what a change an AI app made did, without who made it,
// such as 把「切枪卡顿」标为完成.
func Describe(e store.AIChangeEntry) string {
	t := quote(e.Title)
	switch e.Action {
	case "create_items":
		return "新建" + t
	case "update_item":
		if _, ok := e.After["title"]; ok && len(e.After) == 1 {
			return "把" + quote(store.Text(e.Before, "title")) + "改名为" + quote(store.Text(e.After, "title"))
		}
		var parts []string
		for _, f := range itemFieldLabels {
			if _, ok := e.After[f.key]; ok {
				parts = append(parts, f.label)
			}
		}
		if len(parts) == 0 {
			return "改了" + t
		}
		return "改了" + t + "的" + strings.Join(parts, "、")
	case "set_item_status":
		if e.After["round"] == true && store.ItemStatus(store.Text(e.After, "status")) == store.StatusDone {
			return "完成" + t + "的最后一轮，循环结束"
		}
		switch store.ItemStatus(store.Text(e.After, "status")) {
		case store.StatusDone:
			return "把" + t + "标为完成"
		case store.StatusDoing:
			return "开始" + t
		case store.StatusScheduled:
			at := time.UnixMilli(store.Num(e.After, "scheduledAt")).Format("2006-01-02 15:04")
			if e.After["round"] == true {
				return "完成" + t + "的这一轮，下次 " + at
			}
			if label := store.RepeatLabel(store.Text(e.After, "repeat")); label != "" {
				return "把" + t + "设为循环（" + label + "），下次 " + at
			}
			return "把" + t + "定时到 " + at
		default:
			return "把" + t + "改回待办"
		}
	case "update_project":
		var parts []string
		if _, ok := e.After["description"]; ok {
			parts = append(parts, "改了"+t+"的项目说明")
		}
		if st := store.ProjectStage(store.Text(e.After, "stage")); st != "" {
			parts = append(parts, "把"+t+"的阶段改为"+stageLabels[st])
		}
		if name := store.Text(e.After, "name"); name != "" {
			parts = append(parts, "把"+quote(store.Text(e.Before, "name"))+"改名为"+quote(name))
		}
		if len(parts) == 0 {
			return "改了" + t
		}
		return strings.Join(parts, "，")
	case "create_module":
		return "新建模块" + t
	case "link_items":
		before := quote(store.Text(e.After, "beforeTitle"))
		if store.Text(e.After, "change") == "remove" {
			return "去掉" + before + "和" + t + "的前置关系"
		}
		return "把" + before + "设为" + t + "的前置"
	case "move_items":
		if store.Num(e.Before, "projectId") != 0 && store.Num(e.Before, "projectId") != store.Num(e.After, "projectId") && e.ProjectName != "" {
			return "把" + t + "移到" + quote(e.ProjectName)
		}
		return "移动" + t
	case "trash_items":
		return "把" + t + "移进回收站"
	}
	return e.Action + " " + t
}
