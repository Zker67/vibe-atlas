package cli

import (
	"fmt"
	"strings"
)

// Keep high-volume lists compact. Complex results (project breakdowns,
// edits and partial failures) retain their fields in formatted JSON.
func summary(method string, out map[string]any) string {
	if text, ok := out["text"].(string); ok {
		return text
	}
	var b strings.Builder
	row := func(raw any) {
		item, _ := raw.(map[string]any)
		if item == nil {
			return
		}
		if where, ok := item["where"].(string); ok {
			b.WriteString(where + "  ")
		}
		fmt.Fprintf(&b, "#%v [%v] %v", item["id"], item["status"], item["title"])
		if item["mine"] == true {
			b.WriteString("  · 本次对话")
		}
		if when, ok := item["scheduledAt"].(string); ok {
			b.WriteString("  · " + when)
		}
		if label, ok := item["repeatLabel"].(string); ok && label != "" {
			b.WriteString("  · 循环 " + label)
		}
		b.WriteByte('\n')
	}
	rows := func(field string) {
		list, _ := out[field].([]any)
		for _, v := range list {
			row(v)
		}
	}
	switch method {
	case "get_context":
		fmt.Fprintf(&b, "权限 %v  ·  写入范围 %v\n", out["tierLabel"], out["scopeLabel"])
		if project, ok := out["matchedProject"].(map[string]any); ok {
			fmt.Fprintf(&b, "当前项目 #%v %v › %v\n", project["id"], project["orgName"], project["name"])
		} else {
			b.WriteString("当前目录未匹配项目，请用 --project 指定。\n")
		}
		if session, ok := out["suggestedSession"].(string); ok {
			fmt.Fprintf(&b, "未识别对话。需要分组时，后续命令请带 --session %s\n", session)
		}
		fmt.Fprintf(&b, "\n进行中（共 %v 条）\n", out["doingTotal"])
		rows("doing")
		fmt.Fprintf(&b, "\n已到点（共 %v 条）\n", out["dueTotal"])
		rows("due")
	case "list_items":
		fmt.Fprintf(&b, "共 %v 条\n", out["total"])
		rows("items")
		if cursor, ok := out["nextCursor"].(string); ok {
			fmt.Fprintf(&b, "下一页 --cursor %s\n", cursor)
		}
	case "list_projects":
		list, _ := out["projects"].([]any)
		fmt.Fprintf(&b, "共 %d 个项目\n", len(list))
		for _, v := range list {
			project, _ := v.(map[string]any)
			stage, _ := project["stageLabel"].(string)
			fmt.Fprintf(&b, "#%v %v › %v  %s\n", project["id"], project["orgName"], project["name"], stage)
		}
	case "search":
		hits, _ := out["hits"].([]any)
		fmt.Fprintf(&b, "找到 %d 条\n", len(hits))
		for _, v := range hits {
			hit, _ := v.(map[string]any)
			row(hit["item"])
			if snippet, ok := hit["snippet"].(string); ok {
				b.WriteString("  " + snippet + "\n")
			}
		}
	}
	return b.String()
}
