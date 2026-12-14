// Package cli maps terminal commands to Vibe Atlas's local MCP tools.
// Only the desktop service can read or modify the user's projects.
package cli

import (
	"fmt"
	"strings"
)

// A command's options drive both parsing and --help. The MCP schema still
// owns business constraints such as status, type, stage and batch limits.
type command struct {
	name, method, args, description, options string
}

// readCommand retrieves the content and version needed before replacement.
func (c command) readCommand() string {
	if c.method == "update_project" {
		return "vibe-atlas project show 项目 --json"
	}
	return "vibe-atlas item show ID --json"
}

const (
	projectFlags = "project org"
	noteFlags    = "append replace expected-updated-at"
	itemFlags    = "type module deeplink link-session image"
	globalFlags  = "json session help"
)

var commands = []command{
	{"skill", "", "[主题]", "读取本机版本的简明指南或指定主题", ""},
	{"doctor", "", "", "检查本机接入状态，不启动桌面程序", ""},
	{"version", "", "", "显示程序版本", ""},
	{"context", "get_context", "", "查看当前目录对应的项目、权限、进行中和到点的提醒", ""},
	{"projects", "list_projects", "", "列出项目", "org stage include-finished"},
	{"project show", "get_project", "[项目]", "查看项目说明、阶段、模块和可做的事", projectFlags},
	{"project update", "update_project", "[项目]", "追加或替换项目说明，改名称或阶段", projectFlags + " " + noteFlags + " name stage"},
	{"items", "list_items", "", "列出项目里的改进点", projectFlags + " status type module limit cursor"},
	{"item show", "get_item", "ID", "查看备注、版本、子改进点和前置", ""},
	{"search", "search", "关键词", "跨项目查标题和备注", "org limit"},
	{"item add", "create_items", "标题 | --stdin", "新建改进点，可一次记多条", projectFlags + " " + itemFlags + " note status scheduled-at repeat parent create-module allow-duplicate stdin"},
	{"item update", "update_item", "ID", "改标题、类型、模块、链接和备注", itemFlags + " title " + noteFlags},
	{"item note", "update_item", "ID", "追加或替换 Markdown 备注，可附图片", noteFlags + " image"},
	{"item status", "set_item_status", "ID[,ID…] 状态", "改为 todo、doing、done、scheduled，或用 reopen 重新打开", "scheduled-at repeat"},
	{"module add", "create_module", "名称", "新建模块，已存在时返回已有模块", projectFlags},
	{"item link", "link_items", "前置ID 后续ID", "建立或移除前置关系", "remove"},
	{"item move", "move_items", "ID[,ID…]", "移入指定项目，或在原项目内相对另一条移动", projectFlags + " anchor place"},
	{"item trash", "trash_items", "ID[,ID…]", "移入回收站，子条目保留并上移", ""},
	{"next", "start_next", "[项目]", "列出进行中和没被挡住的待办，请用户选择", "project"},
	{"wrap-up", "wrap_up", "", "汇总这次会话，不自动修改进度", ""},
	{"guide", "get_guide", "[主题]", "兼容命令，读取服务端 MCP 原文。CLI 用法见 vibe-atlas skill", ""},
}

type option struct {
	field string
	value string // empty for switches
	help  string
}

var options = map[string]option{
	"json":                {"", "", "标准输出只写一个 JSON 对象，出错时含 error"},
	"session":             {"", "名称", "跨命令复用同一个分组，优先于环境变量和自动识别的对话"},
	"help":                {"", "", "显示命令帮助"},
	"project":             {"project", "项目", "项目 ID、名称、文件夹里的绝对路径或「杂务」"},
	"org":                 {"org", "组织", "组织 ID 或名称。列出项目或搜索时筛选组织，其他命令需同时指定项目，支持改名后的杂务"},
	"stage":               {"stage", "阶段", "planning / developing / testing / live / paused / finished"},
	"include-finished":    {"includeFinished", "", "包括已完结的项目"},
	"name":                {"name", "名称", "新的项目名"},
	"status":              {"status", "状态", "todo / doing / scheduled / done，列表可用逗号分隔"},
	"type":                {"type", "类型", "improve / bug / feature，列表可用逗号分隔"},
	"module":              {"module", "模块", "模块 ID、名称或「未分类」"},
	"limit":               {"limit", "条数", "限制返回条数"},
	"cursor":              {"cursor", "游标", "上一页返回的 nextCursor"},
	"title":               {"title", "标题", "新的改进点标题"},
	"scheduled-at":        {"scheduledAt", "时间", "定时提醒，ISO 8601、本地日期时间或毫秒时间戳"},
	"repeat":              {"repeat", "规则", "循环定时，搭配 scheduled 和 --scheduled-at：every:2d、every:3h（every:2h:09:00-18:00 限时段）、every:1d:workdays、every:2w:1,4、every:1m:15、every:1m:last、every:1m:3fri，可加 @09:00，空格后可跟 until:2027-03-01、count:10、after-done；也收 RRULE。off 取消循环，不填时保留原来的循环"},
	"parent":              {"parent", "ID", "放到已有改进点下面"},
	"create-module":       {"createModule", "", "指定的模块不存在时创建"},
	"allow-duplicate":     {"allowDuplicate", "", "确认需要另一条同名改进点时使用"},
	"deeplink":            {"deeplink", "链接", "与 --link-session 二选一，更新时用空字符串清空"},
	"link-session":        {"linkSession", "", "链接当前 AI 对话，需要可识别的真实对话 ID"},
	"image":               {"images", "图片路径", "将本机图片放进备注，可重复指定"},
	"note":                {"note", "正文", "初始 Markdown 备注，用 - 读取标准输入"},
	"append":              {"append", "正文", "追加 Markdown，用 - 读取标准输入"},
	"replace":             {"replace", "正文", "整段替换，用 - 读取标准输入，须带 --expected-updated-at"},
	"expected-updated-at": {"expectedUpdatedAt", "版本", "上次读取返回的 updatedAt 毫秒值"},
	"stdin":               {"stdin", "", `从标准输入读 JSON 数组，如 [{"title":"整理文档"},{"title":"补图","parentInBatch":1}]，仅搭配 --project 和 --org`},
	"remove":              {"remove", "", "去掉这条前置关系"},
	"anchor":              {"anchor", "ID", "在当前项目内相对哪一条移动，与 --project 二选一"},
	"place":               {"place", "位置", "配合 --anchor 指定 before / after / inside"},
}

func help(name string) (string, error) {
	var b strings.Builder
	if name == "" {
		b.WriteString("用法  vibe-atlas <命令> [参数] [选项]\n\n")
	}
	var flags string
	for _, c := range commands {
		switch {
		case name == c.name:
			fmt.Fprintf(&b, "vibe-atlas %s %s\n%s\n", c.name, c.args, c.description)
			flags = c.options
		case name == "" || strings.HasPrefix(c.name, name+" "):
			fmt.Fprintf(&b, "  %-17s %s\n", c.name, c.description)
		}
	}
	if b.Len() == 0 {
		return "", fmt.Errorf("没有命令 %q，请运行 vibe-atlas --help", name)
	}
	b.WriteString("\n")
	for _, key := range strings.Fields(flags + " " + globalFlags) {
		opt := options[key]
		fmt.Fprintf(&b, "  --%-24s %s\n", strings.TrimSpace(key+" "+opt.value), opt.help)
	}
	if name == "" {
		b.WriteString("\n用 vibe-atlas <命令> --help 查看参数。用 vibe-atlas skill 了解工作流。\n")
	}
	if strings.Contains(flags, "project") && name != "item move" {
		b.WriteString("\n未指定项目时使用当前目录匹配的项目。没有匹配时请明确指定项目。\n")
	}
	if name == "skill" {
		fmt.Fprintf(&b, "\n主题可选 %s、all。entry 输出供其他软件安装的 SKILL.md。\n", strings.Join(topics, "、"))
	}
	return strings.TrimSpace(b.String()), nil
}
