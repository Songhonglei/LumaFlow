package business

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestBusinessFlowCompileRoutesAndTrustedConnections(t *testing.T) {
	flow := domain.BusinessFlow{
		ID: "example", ProjectID: "payroll", Name: "Material", Version: 1,
		Fields: []domain.BusinessField{{Key: "topic", Label: "Topic", Type: "text"}},
		Nodes: []domain.BusinessNode{
			{ID: "route", Name: "Route", Type: "condition", Field: "input.topic", Equals: "missing"},
			{ID: "local", Name: "Prepare", Type: "script", Config: "summary", After: []string{"route"}, Route: "true"},
			{ID: "remote", Name: "Review", Type: "llm", Config: "approved", After: []string{"route"}, Route: "false"},
			{ID: "sign", Name: "Sign", Type: "approval", Assignee: 7, After: []string{"local", "remote"}},
		},
	}
	c := Catalog{
		Connections: []Connection{{ID: "approved", Kind: "llm", Endpoint: "https://models.example.test/v1/chat/completions", Model: "regular", Secret: "LUMALOOP_SECRET_MODEL", Projects: []string{"payroll"}}},
		SandboxID:   "native", CanApprove: func(id int64) bool { return id == 7 },
	}
	wf, err := c.Compile(flow)
	if err != nil {
		t.Fatal(err)
	}
	if !wf.Business || len(wf.Edges) != 4 || wf.Edges[0].When != "branch:true" || wf.Edges[1].When != "branch:false" || wf.Nodes[2].BusinessSecret != "LUMALOOP_SECRET_MODEL" {
		t.Fatalf("unexpected compilation %+v", wf)
	}
	flow.ProjectID = "other"
	if _, err := c.Compile(flow); err == nil || !strings.Contains(err.Error(), "已授权") {
		t.Fatalf("cross-space connector accepted: %v", err)
	}
	flow.ProjectID = "payroll"
	flow.Nodes[0].After = []string{"sign"}
	if _, err := c.Compile(flow); err == nil || !strings.Contains(err.Error(), "循环") {
		t.Fatalf("cycle accepted: %v", err)
	}
	flow.Nodes[0].After = nil
	flow.Nodes[2].Route = "true"
	if _, err := c.Compile(flow); err == nil || !strings.Contains(err.Error(), "默认") {
		t.Fatalf("missing route accepted: %v", err)
	}
}

func TestBusinessInputTypesAndAttachmentSize(t *testing.T) {
	flow := domain.BusinessFlow{Fields: []domain.BusinessField{
		{Key: "day", Label: "Date", Type: "date", Required: true},
		{Key: "confirmed", Label: "Confirmed", Type: "boolean", Required: true},
		{Key: "file", Label: "File", Type: "attachment"},
	}}
	input := map[string]any{"day": "2026-10-31", "confirmed": false, "unmapped": "ignore"}
	output, err := ValidateInput(flow, input)
	if err != nil || output["confirmed"] != false || len(output) != 2 {
		t.Fatalf("unexpected mapped input %+v, %v", output, err)
	}
	input["day"] = "2026-02-30"
	if _, err := ValidateInput(flow, input); err == nil {
		t.Fatal("invalid date accepted")
	}
	input["day"] = "2026-10-31"
	input["file"] = map[string]any{"name": "rows.csv", "text": strings.Repeat("x", 65*1024)}
	if _, err := ValidateInput(flow, input); err == nil {
		t.Fatal("oversized file accepted")
	}
}
