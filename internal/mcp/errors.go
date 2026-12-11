package mcp

import (
	"encoding/json"
	"fmt"
)

// The codes of the errors an AI app is to handle in a set way.
const (
	CodePermissionDenied = "permission_denied" // the tier does not allow it: ask the user
	CodeUserEditing      = "user_editing"      // the user is writing in that text: wait, or add an item
	CodeVersionConflict  = "version_conflict"  // the text changed since it was read: merge and retry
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
