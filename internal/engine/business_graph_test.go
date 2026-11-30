package engine

import (
	"reflect"
	"testing"

	"agentflow/internal/domain"
)

func TestBusinessJoinSkipsInactivePathsAndWaitsForParallelWork(t *testing.T) {
	wf := domain.WorkflowDefinition{Business: true, Nodes: []domain.WorkflowNode{
		{ID: "choice"}, {ID: "yes"}, {ID: "no"}, {ID: "parallel"}, {ID: "join"},
	}, Edges: []domain.WorkflowEdge{
		{Source: "choice", Target: "yes", When: "branch:true"},
		{Source: "choice", Target: "no", When: "branch:false"},
		{Source: "yes", Target: "join"}, {Source: "no", Target: "join"}, {Source: "parallel", Target: "join"},
	}}
	run := domain.Run{Nodes: map[string]*domain.NodeRun{
		"choice": {Status: "succeeded", Output: "luma-route:true\n"},
		"yes":    {Status: "pending"}, "no": {Status: "pending"},
		"parallel": {Status: "running"}, "join": {Status: "pending"},
	}}
	ready, skipped := businessNodeStates(wf, run)
	if len(ready) != 1 || ready[0].ID != "yes" || !reflect.DeepEqual(skipped, []string{"no"}) {
		t.Fatalf("ready=%v skipped=%v", ready, skipped)
	}
	run.Nodes["yes"].Status, run.Nodes["no"].Status = "succeeded", "skipped"
	if ready := readyNodes(wf, run); len(ready) != 0 {
		t.Fatalf("parallel join ran early: %+v", ready)
	}
	run.Nodes["parallel"].Status = "failed"
	if ready, skip := businessNodeStates(wf, run); len(ready) > 0 || len(skip) > 0 {
		t.Fatalf("failed path must block the join: ready=%v skipped=%v", ready, skip)
	}
	run.Nodes["parallel"].Status = "succeeded"
	if ready := readyNodes(wf, run); len(ready) != 1 || ready[0].ID != "join" {
		t.Fatalf("join not ready: %+v", ready)
	}
	run.Nodes["join"].Status = "succeeded"
	if !allSucceeded(wf, run) {
		t.Fatal("business workflow did not settle with an inactive branch")
	}
	wf.Business = false
	if allSucceeded(wf, run) {
		t.Fatal("legacy workflow must retain its original completion rules")
	}
}
