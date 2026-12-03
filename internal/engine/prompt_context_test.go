package engine

import (
	"encoding/json"
	"strings"
	"testing"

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

func TestLegacyBusinessSharedAgentUsesPublishedRoleAndParameters(t *testing.T) {
	t.Parallel()
	const snapshot = `{
		"business": true,
		"businessAgents": {"shared_test": {"id": "shared_test", "prompt": "按当前场景审核"}},
		"nodes": [{"id": "review", "type": "agent", "agentId": "shared_test", "businessDefaults": {"region": "财务"}}]
	}`
	var wf domain.WorkflowDefinition
	if err := json.Unmarshal([]byte(snapshot), &wf); err != nil {
		t.Fatal(err)
	}
	saved, found := workflowAgent(nil, wf, wf.Nodes[0].AgentID)
	if !found || saved.Prompt != "按当前场景审核" {
		t.Fatalf("missing published role: %+v", saved)
	}
	prompt := applyPromptPlaceholders(nil, wf, wf.Nodes[0], &saved, domain.Run{})
	if !strings.Contains(prompt, saved.Prompt) || !strings.Contains(prompt, `"region":"财务"`) {
		t.Fatalf("missing published role or parameters in prompt: %q", prompt)
	}
}
