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
		Connections: []Connection{{ID: "approved", Kind: "llm", Endpoint: "https://models.example.test/v1/chat/completions", Model: "regular", Secret: "LUMAFLOW_SECRET_MODEL", Projects: []string{"payroll"}}},
		SandboxID:   "native", CanApprove: func(id int64) bool { return id == 7 },
	}
	wf, err := c.Compile(flow)
	if err != nil {
		t.Fatal(err)
	}
	if !wf.Business || len(wf.Edges) != 4 || wf.Edges[0].When != "branch:true" || wf.Edges[1].When != "branch:false" || wf.Nodes[2].BusinessSecret != "LUMAFLOW_SECRET_MODEL" {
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

func TestBusinessDraftFieldWidth(t *testing.T) {
	for _, tc := range []struct {
		width string
		valid bool
	}{
		{"", true}, {"full", true}, {"half", true}, {"quarter", false},
	} {
		flow := domain.BusinessFlow{
			Name:   "Material",
			Fields: []domain.BusinessField{{Key: "topic", Label: "Topic", Type: "text", Width: tc.width}},
		}
		if err := ValidateDraft(flow); (err == nil) != tc.valid {
			t.Errorf("width %q: valid = %t, got %v", tc.width, tc.valid, err)
		}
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
	for _, size := range []int{65000, 65535, 65536} {
		// Include UTF-8 and JSON-escaped text while keeping the exact byte size.
		content := strings.Repeat("中", size/3-1) + strings.Repeat("<", size%3+3)
		input["file"] = map[string]any{"name": "rows.csv", "text": content}
		if mapped, err := ValidateInput(flow, input); err != nil || mapped["file"].(map[string]any)["text"] != content {
			t.Fatalf("attachment of %d bytes: %v", size, err)
		}
	}
	for _, file := range []map[string]any{
		{"name": "rows.csv", "text": strings.Repeat("x", 65537)},
		{"name": "contract.PDF", "text": "text"},
		{"name": "contract.docx", "text": "text"},
		{"name": "renamed.txt", "text": "\xef\xbb\xbf%PDF-1.4\n"},
		{"name": "renamed.txt", "text": "PK\x03\x04"},
		{"name": "wrong.txt", "text": 42},
		{"name": "wrong.txt", "missingText": ""},
	} {
		input["file"] = file
		if _, err := ValidateInput(flow, input); err == nil {
			t.Fatalf("invalid file %q accepted", file["name"])
		}
	}

	flow.Fields = append(flow.Fields, domain.BusinessField{Key: "other", Label: "Other", Type: "attachment"})
	input["file"] = map[string]any{"name": "rows.csv", "text": strings.Repeat("x", attachmentLimit)}
	input["other"] = input["file"]
	if _, err := ValidateInput(flow, input); err != nil {
		t.Fatalf("two plain text files fit within the request limit: %v", err)
	}
	input["file"] = map[string]any{"name": "rows.csv", "text": strings.Repeat("\\", attachmentLimit)}
	input["other"] = input["file"]
	if _, err := ValidateInput(flow, input); err == nil {
		t.Fatal("two JSON-escaped files exceeded the form limit but were accepted")
	}
}
