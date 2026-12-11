package mcp

import (
	"context"
	"embed"
	"fmt"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Instructions are what the server tells AI apps as they connect; most put
// them in the model's system prompt. The full guide is in guide/, which
// get_guide and the atlas://guide/ resources give. Rules come from
// docs/product.md: change both together.
const Instructions = `Vibe Atlas 是一个人用的本地项目管理中枢：用户做氛围编程时，把冒出来的改进、bug、新需求随手记下来，一条条挑出来发给 AI，自己标进度；项目全貌由这些记录自动汇总出来。

结构：组织 → 项目（每个组织还有一个「杂务」）→ 模块 → 改进点（可以有子改进点，层数不限；改进点之间可以有「前置」，表示先后）。
改进点的类型：improve 改进 / bug / feature 新需求。状态：todo 待办 / scheduled 定时 / doing 进行中 / done 完成。
项目的阶段（stage）和改进点的状态（status）是两回事：planning 立项中 / developing 开发中 / testing 测试中 / live 上线中 / paused 搁置中 / finished 完结。

使用规矩：
1. 先调用 get_context，传入你的工作目录，了解当前项目和进行中的事。第一次使用时调用 get_guide 读完整说明。
2. 一条改进点 = 一件可以单独交给 AI 做完的事。新想法记成新的改进点，不要塞进别的条目的备注里。
3. 进度由用户掌控：没有用户的明确要求，不要把待办改成进行中，也不要打勾完成；做完一件事后，可以问用户要不要标完成。
4. 进行中没有数量限制，不要因为已经有进行中的条目就拒绝开始新的。
5. 备注默认追加，不要整段替换；替换时必须带上 get_item 返回的 updatedAt。
6. 删除只会进回收站；不要为了「整理」而删除用户的记录。
7. 你的每次改动都会被记下来，并在界面上标成「AI 改过」。改完后用一两句话告诉用户你改了什么。`

//go:embed guide/*.md
var guideFS embed.FS

// guideTopics are the topics of the guide, in order, with their titles.
var guideTopics = []struct{ name, title string }{
	{"philosophy", "设计初衷和理念"},
	{"concepts", "概念"},
	{"rules", "规则"},
	{"workflow", "推荐用法"},
	{"tools", "工具怎么用"},
}

// Guide returns the guide on topic, or all of it for "".
func Guide(topic string) (string, error) {
	var parts []string
	for _, t := range guideTopics {
		if topic != "" && topic != t.name {
			continue
		}
		b, err := guideFS.ReadFile("guide/" + t.name + ".md")
		if err != nil {
			return "", err
		}
		parts = append(parts, strings.TrimSpace(string(b)))
	}
	if len(parts) == 0 {
		names := make([]string, len(guideTopics))
		for i, t := range guideTopics {
			names[i] = t.name
		}
		return "", fmt.Errorf("没有「%s」这个主题，可以是：%s", topic, strings.Join(names, "、"))
	}
	return strings.Join(parts, "\n\n---\n\n"), nil
}

// addGuide serves each topic as a resource, atlas://guide/<topic>.
func (s *Service) addGuide() {
	for _, t := range guideTopics {
		uri := "atlas://guide/" + t.name
		name := t.name
		s.server.AddResource(&sdk.Resource{URI: uri, Name: "guide-" + name, Title: "Vibe Atlas：" + t.title, MIMEType: "text/markdown",
			Description: "Vibe Atlas 使用说明：" + t.title},
			func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
				text, err := Guide(name)
				if err != nil {
					return nil, err
				}
				return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{URI: uri, MIMEType: "text/markdown", Text: text}}}, nil
			})
	}
}
