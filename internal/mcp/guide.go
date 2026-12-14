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
定时可以循环（repeat：每 N 小时 / 天 / 周 / 月，如 every:2w:1,4@09:00）：循环的改进点标为完成只完成这一轮，会回到定时、排到下一次，到了结束条件才真正完成。
项目的阶段（stage）和改进点的状态（status）是两回事：planning 立项中 / developing 开发中 / testing 测试中 / live 上线中 / paused 搁置中 / finished 完结。

使用规矩：
- 先调用 get_context，传入工作目录，了解当前项目和进行中的事。需要设计理念、结构或规则时，用 get_guide 读对应主题。
` + Principles + `

如果 get_context 报告 Vibe Atlas 用不了，把原因转告用户；用户处理好之后再调用一次 get_context 就能继续，不用重启对话。`

// Principles go to agents through both MCP and the CLI's offline guide.
const Principles = `- 一条改进点对应一件能独立做完的事。新想法单独记，先查重。
- 进度由用户掌控。没有用户的明确要求，不要改状态、打勾完成或删除。进行中没有数量限制。
- 备注和项目说明默认追加。替换前先读最新内容，带上返回的 updatedAt。
- 删除只进回收站。每次改动都会留痕，改完告诉用户你改了什么。`

//go:embed guide/*.md
var guideFS embed.FS

// guideTopics are the topics of the guide, in order, with their titles
// and when to read them.
var guideTopics = []struct{ name, title, when string }{
	{"philosophy", "设计初衷和理念", "为什么这样设计、哪些事不做。用户问到设计理念，或者拿不准该不该替用户做决定时读。"},
	{"concepts", "概念", "组织、项目、杂务、模块、改进点、子改进点、前置、可以开始，阶段和状态的区别。要拆分、设前置、改阶段之前读。"},
	{"rules", "规则", "写数据前要知道的规则：名称、状态、结构、删除。第一次要改数据，或者不确定能不能这样改时读。"},
	{"workflow", "推荐用法", "开始做事、做事时、收尾时分别怎么用，哪些事不要做。"},
	{"tools", "工具怎么用", "每个工具什么时候用、提示词、四种固定错误码和处理办法。遇到 permission_denied、duplicate 这类错误时读。"},
}

// topicAll is the topic of get_guide that is the whole guide.
const topicAll = "all"

func guideTopicNames() []string {
	names := make([]string, len(guideTopics))
	for i, t := range guideTopics {
		names[i] = t.name
	}
	return names
}

// GuideIndex lists the topics of the guide, each with when to read it:
// what get_guide gives without a topic.
func GuideIndex() string {
	var b strings.Builder
	b.WriteString("Vibe Atlas 使用说明的目录。日常使用看连接时给的几条规矩就够了，需要时再读对应的主题（get_guide 带上 topic，或读资源 atlas://guide/<主题>）：\n\n")
	for _, t := range guideTopics {
		fmt.Fprintf(&b, "- %s %s：%s\n", t.name, t.title, t.when)
	}
	b.WriteString("\ntopic 为 all 时返回全部内容。")
	return b.String()
}

// Guide returns the guide on topic, or all of it for "all".
func Guide(topic string) (string, error) {
	var parts []string
	for _, t := range guideTopics {
		if topic != topicAll && topic != t.name {
			continue
		}
		b, err := guideFS.ReadFile("guide/" + t.name + ".md")
		if err != nil {
			return "", err
		}
		parts = append(parts, strings.TrimSpace(string(b)))
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("没有「%s」这个主题，可以是：%s", topic, strings.Join(append(guideTopicNames(), topicAll), "、"))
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
