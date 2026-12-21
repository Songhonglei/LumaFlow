package business

import (
	"fmt"
	"strings"

	"agentflow/internal/domain"
)

type Template struct {
	Format int                    `json:"format"`
	Name   string                 `json:"name"`
	Fields []domain.BusinessField `json:"fields"`
	Nodes  []domain.BusinessNode  `json:"nodes"`
}

func TemplateResource(kind string) bool {
	switch kind {
	case "approval", "agent", "api", "external_agent", "mcp", "llm", "subflow":
		return true
	default:
		return false
	}
}

func ExportTemplate(flow domain.BusinessFlow) Template {
	nodes := make([]domain.BusinessNode, len(flow.Nodes))
	for i, node := range flow.Nodes {
		if TemplateResource(node.Type) {
			node.Assignee, node.Config, node.Assignees = 0, "", nil
		}
		nodes[i] = node
	}
	return Template{Format: 1, Name: flow.Name, Fields: flow.Fields, Nodes: nodes}
}

func (t Template) Draft() (domain.BusinessFlow, error) {
	flow := domain.BusinessFlow{Name: strings.TrimSpace(t.Name), Fields: t.Fields, Nodes: t.Nodes}
	if t.Format != 1 {
		return flow, fmt.Errorf("此模板格式版本不受支持")
	}
	if err := ValidateDraft(flow); err != nil {
		return flow, err
	}
	seen := map[string]bool{}
	for _, node := range flow.Nodes {
		if !identifier.MatchString(node.ID) || node.ID == "input" || seen[node.ID] ||
			strings.TrimSpace(node.Name) == "" || len(node.Name) > 400 || len(node.Prompt) > 8000 ||
			len(node.After) > 40 || len(node.Mapping) > 32 || len(node.Outputs) > 32 || node.Assignee != 0 || len(node.Assignees) > 0 {
			return flow, fmt.Errorf("节点「%s」的名称或配置无效", node.Name)
		}
		seen[node.ID] = true
		switch {
		case TemplateResource(node.Type) && node.Config == "":
		case node.Type == "script" && (node.Config == "summary" || node.Config == "negative_balances"):
		case node.Type == "condition" && node.Config == "":
		default:
			return flow, fmt.Errorf("节点「%s」的类型或资源引用无效", node.Name)
		}
	}
	for _, node := range flow.Nodes {
		for _, id := range node.After {
			if !seen[id] || node.ID == id {
				return flow, fmt.Errorf("节点「%s」的前置节点无效", node.Name)
			}
		}
	}
	return flow, nil
}
