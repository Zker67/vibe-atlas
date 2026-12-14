package mcp

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Zker67/vibe-atlas/internal/store"
)

// The codes of the errors an AI app is to handle in a set way.
const (
	CodePermissionDenied = "permission_denied" // the tier does not allow it: ask the user
	CodeUserEditing      = "user_editing"      // the user is writing in that text: wait, or add an item
	CodeVersionConflict  = "version_conflict"  // the text changed since it was read: merge and retry
	CodeDuplicate        = "duplicate"         // an item of that title is there already: tell the user, add to it
)

// codedError is a tool error with a code and data, written into the
// error's text, which is what the AI app reads.
type codedError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *codedError) Error() string {
	b, _ := json.MarshalIndent(e, "", "  ")
	return fmt.Sprintf("%s：%s\n%s", e.Code, e.Message, b)
}

func denied(have, need Tier) error {
	return &codedError{Code: CodePermissionDenied,
		Message: fmt.Sprintf("当前的 AI 接入权限是「%s」，这个操作需要「%s」。请告诉用户：如果需要，到 Vibe Atlas 的 设置 → AI 接入 调整权限。", have.Label(), need.Label()),
		Data:    map[string]string{"tier": string(have), "need": string(need)}}
}

func editing(what string) error {
	return &codedError{Code: CodeUserEditing,
		Message: fmt.Sprintf("用户正在 Vibe Atlas 里编辑这条的%s，为了不覆盖用户正在写的内容，这次修改被拒绝了。请稍后再试，或者把内容记成一条新的子改进点。", what)}
}

func conflict(current string, updatedAt int64) error {
	return &codedError{Code: CodeVersionConflict,
		Message: "内容在你读取之后被改过了。请基于下面的最新内容重新修改，并带上新的 updatedAt。",
		Data:    map[string]any{"current": current, "updatedAt": updatedAt}}
}

// outOfScope refuses a change to target outside the scope: home is the
// project of the folder the AI app works in, when there is one.
func outOfScope(home *store.Project, target store.Project) error {
	data := map[string]any{"scope": string(ScopeFolder), "target": target.Name, "matched": ""}
	var msg string
	if home == nil {
		msg = fmt.Sprintf("写入范围是「%s」，而这次对话所在的文件夹没有绑定任何项目，所以不能改「%s」。", ScopeFolder.Label(), target.Name)
	} else {
		data["matched"] = home.Name
		msg = fmt.Sprintf("写入范围是「%s」：这次对话只能改「%s」和它所在组织的杂务，不能改「%s」。", ScopeFolder.Label(), home.Name, target.Name)
	}
	return &codedError{Code: CodePermissionDenied,
		Message: msg + "请告诉用户：如果需要，到 Vibe Atlas 的 设置 → AI 接入 把写入范围改成全部项目，或者在目标项目的文件夹里打开对话。",
		Data:    data}
}

// duplicateEntry is an item of a batch whose title an item to do has
// already.
type duplicateEntry struct {
	// Index is the place of the new item in the batch, from 1.
	Index    int     `json:"index"`
	Title    string  `json:"title"`
	Existing ItemRef `json:"existing"`
}

func (c *call) duplicates(list []duplicateEntry) error {
	parts := make([]string, len(list))
	for i, d := range list {
		if d.Existing.ID == 0 {
			parts[i] = fmt.Sprintf("第 %d 条「%s」和这一批里前面的一条重复", d.Index, d.Title)
		} else {
			parts[i] = fmt.Sprintf("第 %d 条「%s」已经有了：#%d「%s」（%s）", d.Index, d.Title, d.Existing.ID, d.Existing.Title, statusLabels[store.ItemStatus(d.Existing.Status)])
		}
	}
	msg := strings.Join(parts, "；") + "。这一批都没有新建。"
	if !isCLI(c.client) {
		msg += "请告诉用户已经有这一条；要补充内容，用 update_item 追加到已有的那条。如果确实是另一件事，改一下标题，或者给这一条加 allowDuplicate: true。"
	}
	return &codedError{Code: CodeDuplicate,
		Message: msg,
		Data:    map[string]any{"duplicates": list}}
}
