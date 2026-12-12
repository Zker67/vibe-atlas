package mcp

import "slices"

// Tier is how far the user lets AI apps go, set in 设置 → AI 接入.
type Tier string

// The tiers, each allowing what the one before does, and more.
const (
	TierOff  Tier = "off"  // 关闭: the app serves no MCP
	TierRead Tier = "read" // 只读
	TierEdit Tier = "edit" // 可改内容: write, but not statuses, stages, names or the trash
	TierFull Tier = "full" // 完全
)

// Valid tells whether t is one of the tiers.
func (t Tier) Valid() bool {
	switch t {
	case TierOff, TierRead, TierEdit, TierFull:
		return true
	}
	return false
}

// Label is the tier's name in the app.
func (t Tier) Label() string {
	switch t {
	case TierRead:
		return "只读"
	case TierEdit:
		return "可改内容"
	case TierFull:
		return "完全"
	}
	return "关闭"
}

func (t Tier) rank() int {
	switch t {
	case TierRead:
		return 1
	case TierEdit:
		return 2
	case TierFull:
		return 3
	}
	return 0
}

// Allows tells whether t is at least need.
func (t Tier) Allows(need Tier) bool { return t.rank() >= need.rank() }

// toolTiers is the least tier each tool needs. update_project needs more
// for its stage and name than for its description; set in the tool.
var toolTiers = map[string]Tier{
	"get_context":     TierRead,
	"list_projects":   TierRead,
	"get_project":     TierRead,
	"list_items":      TierRead,
	"get_item":        TierRead,
	"search":          TierRead,
	"get_guide":       TierRead,
	"create_items":    TierEdit,
	"update_item":     TierEdit,
	"update_project":  TierEdit,
	"create_module":   TierEdit,
	"link_items":      TierEdit,
	"move_items":      TierEdit,
	"set_item_status": TierFull,
	"trash_items":     TierFull,
}

// ToolsOf lists the tools tier t allows, by name.
func ToolsOf(t Tier) []string {
	var out []string
	for name, need := range toolTiers {
		if t.Allows(need) && t != TierOff {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// Scope is which projects AI apps may change, set in 设置 → AI 接入 below
// the tier. A guard against an AI app going to the wrong project, not a
// boundary: a program on this machine that reads the token connects as it
// likes.
type Scope string

// The scopes.
const (
	ScopeAll    Scope = "all"    // 全部项目: out of the box
	ScopeFolder Scope = "folder" // 只限当前文件夹的项目
)

// Valid tells whether s is one of the scopes.
func (s Scope) Valid() bool { return s == ScopeAll || s == ScopeFolder }

// Label is the scope's name in the app.
func (s Scope) Label() string {
	if s == ScopeFolder {
		return "只限当前文件夹的项目"
	}
	return "全部项目"
}
