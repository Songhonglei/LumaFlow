package business

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestBusinessSubflowScopesInputAndExportsOnlyMappedOutput(t *testing.T) {
	field := domain.BusinessField{Key: "period", Label: "账期", Type: "text", Required: true}
	child := domain.BusinessFlow{ID: "child", ProjectID: "space", Name: "子流程", Version: 1,
		Fields: []domain.BusinessField{field}, Nodes: []domain.BusinessNode{
			{ID: "summary", Name: "检查", Type: "script", Config: "summary", Mapping: map[string]string{"period": "input.period"}},
		},
	}
	catalog := Catalog{}
	compiled, err := catalog.Compile(child)
	if err != nil {
		t.Fatal(err)
	}
	release := domain.BusinessRelease{Number: 1, ProjectID: "space", FlowID: child.ID, Definition: child, Workflow: compiled}
	catalog.Subflow = func(id string) (domain.BusinessRelease, error) { return release, nil }
	parent := domain.BusinessFlow{ID: "parent", ProjectID: "space", Name: "月结", Version: 1,
		Fields: []domain.BusinessField{field, {Key: "month", Label: "指定月份", Type: "text"}}, Nodes: []domain.BusinessNode{
			{ID: "check", Name: "调用", Type: "subflow", Config: "child-v1", Mapping: map[string]string{"period": "input.month"},
				Outputs: map[string]string{"total": "summary.count", "detail": "summary.fields"}},
			{ID: "post", Name: "后续", Type: "script", Config: "summary", After: []string{"check"}, Mapping: map[string]string{"total": "check.total"}},
		},
	}
	wf, err := catalog.Compile(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(wf.Nodes) != 4 || len(wf.Edges) != 3 || wf.Nodes[2].ID != "check" {
		t.Fatalf("unexpected graph: %v", wf.Edges)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is needed to verify compiled scripts")
	}
	dir := t.TempDir()
	for _, node := range wf.Nodes {
		cmd := exec.Command("python3", "-c", node.Script)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(`{"period":"root","month":"2026-11"}`)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", node.Name, err, output)
		}
	}
	result, err := os.ReadFile(filepath.Join(dir, "luma", "check.json"))
	if err != nil || string(result) == "" || !strings.Contains(string(result), `"period": "2026-11"`) || strings.Contains(string(result), "root") {
		t.Fatalf("subflow output = %s, %v", result, err)
	}
	parent.Nodes[0].Mapping = nil
	if _, err := catalog.Compile(parent); err == nil || !strings.Contains(err.Error(), "必填输入") {
		t.Fatalf("required mapping error = %v", err)
	}
	parent.Nodes[0].Mapping = map[string]string{"period": "input.month"}
	catalog.Subflow = func(id string) (domain.BusinessRelease, error) {
		release.Workflow.BusinessSubflows = []string{parent.ID}
		return release, nil
	}
	if _, err := catalog.Compile(parent); err == nil || !strings.Contains(err.Error(), "循环") {
		t.Fatalf("cycle error = %v", err)
	}
	catalog.Subflow = func(id string) (domain.BusinessRelease, error) {
		return domain.BusinessRelease{}, fmt.Errorf("missing")
	}
	if _, err := catalog.Compile(parent); err == nil {
		t.Fatal("missing subflow accepted")
	}
}
