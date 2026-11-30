package engine

import (
	"strings"
	"testing"

	"agentflow/internal/business"
	"agentflow/internal/domain"
)

// A role node's brief comes from the role prompt alone: the node's taskPrompt
// (an approval node's 「需要确认什么」) never reaches it, while the run input
// and upstream output always do, exactly once.
func TestRunContextReachesRolesAndNodeTaskPromptDoesNot(t *testing.T) {
	t.Parallel()
	wf := domain.WorkflowDefinition{Edges: []domain.WorkflowEdge{{Source: "source", Target: "report"}}}
	node := domain.WorkflowNode{ID: "report", TaskPrompt: "撰写中文简报"}
	run := domain.Run{Input: "验证图片、PPT 和网页", Nodes: map[string]*domain.NodeRun{"source": {Output: "已完成前置调研"}}}
	for _, role := range []*domain.AgentDefinition{nil, {Name: "分析师"}, {Prompt: "完成分析"}, {Prompt: "{{input}}\n{{upstream}}"}} {
		got := applyPromptPlaceholders(nil, wf, node, role, run)
		if strings.Contains(got, node.TaskPrompt) || strings.Contains(got, "本节点任务") {
			t.Fatalf("node taskPrompt must not reach a role node: %s", got)
		}
		for _, content := range []string{run.Input, "已完成前置调研"} {
			if strings.Count(got, content) != 1 {
				t.Fatalf("run context must appear exactly once (%q): %s", content, got)
			}
		}
	}
}

func TestBusinessSharedAgentUsesPublishedRoleAndParameters(t *testing.T) {
	t.Parallel()
	role := domain.AgentDefinition{ID: "shared_test", Name: "审核角色", Prompt: "按当前场景审核"}
	flow := domain.BusinessFlow{ID: "review", Name: "审核", ProjectID: "finance", Version: 4,
		Nodes: []domain.BusinessNode{{ID: "review", Name: "审核", Type: "agent", Config: role.ID}}}
	catalog := business.Catalog{Shared: map[string]business.SharedResourceSnapshot{
		role.ID: {Pin: "published-pin", Agent: role, Parameters: map[string]any{"region": "财务"}},
	}}
	wf, err := catalog.Compile(flow)
	if err != nil {
		t.Fatal(err)
	}
	if wf.BusinessResourcePins[role.ID] != "published-pin" {
		t.Fatalf("missing resource pin: %v", wf.BusinessResourcePins)
	}
	saved, found := workflowAgent(nil, wf, role.ID)
	if !found || saved.Prompt != role.Prompt {
		t.Fatalf("missing published role: %+v", saved)
	}
	prompt := applyPromptPlaceholders(nil, wf, wf.Nodes[0], &saved, domain.Run{})
	if !strings.Contains(prompt, role.Prompt) || !strings.Contains(prompt, `"region":"财务"`) {
		t.Fatalf("missing published role or parameters in prompt: %q", prompt)
	}
}
