package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestBusinessMonitorDetectsAndRecoversWithoutDuplicateDeliveries(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	now := time.Now().UTC().Truncate(time.Second)
	start := now.Add(-48 * time.Hour)
	save := func(value any) {
		t.Helper()
		if err := store.DB.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := store.PutProject(domain.Project{ID: "ops", Name: "Operations"}); err != nil {
		t.Fatal(err)
	}
	nodes := []domain.BusinessNode{{ID: "review", Name: "Review", Type: "approval", Assignee: 37}, {ID: "script", Name: "Script", Type: "script"}}
	flow := domain.BusinessFlow{ID: "live", ProjectID: "ops", Version: 1, Name: "Live", Nodes: nodes}
	save(&flow)
	save(&domain.BusinessFlow{ID: "idle", ProjectID: "ops", Version: 1, Name: "Idle"})
	published := now.AddDate(0, 0, -100)
	save(&domain.BusinessRelease{ID: "idle-v1", ProjectID: "ops", FlowID: "idle", Number: 1, CreatedAt: published})
	save(&domain.BusinessRelease{ID: "live-v1", ProjectID: "ops", FlowID: "live", Number: 1, Definition: flow, CreatedAt: published})
	sub := domain.BusinessSubscription{ID: "ops-group", ProjectID: "ops", Name: "Ops", Events: []string{"monitor.opened", "monitor.recovered"}}
	if err := store.CreateBusinessSubscription(&sub); err != nil {
		t.Fatal(err)
	}
	saveRun := func(id string, status string, node domain.NodeRun) domain.Run {
		t.Helper()
		run := domain.BusinessRun{ID: id, ProjectID: "ops", ReleaseID: "live-v1", OwnerID: 20, Attempt: 1, RequestKey: id, CreatedAt: start}
		save(&run)
		exec := domain.Run{ID: run.EngineID(), Status: status, Nodes: map[string]*domain.NodeRun{node.NodeID: &node}}
		if err := store.PutRun(exec); err != nil {
			t.Fatal(err)
		}
		return exec
	}
	stalled := saveRun("stuck", "running", domain.NodeRun{NodeID: "script", Status: "running", Attempt: 1, StartedAt: start})
	waiting := saveRun("waiting", "waiting", domain.NodeRun{NodeID: "review", Status: "waiting_approval", Attempt: 1, StartedAt: start})
	delayed := saveRun("delayed", "waiting", domain.NodeRun{NodeID: "review", Status: "waiting_approval", Attempt: 1, StartedAt: start})
	save(&domain.BusinessDecision{ID: "delayed:1:review:1", RunID: "delayed", Attempt: 1, NodeID: "review", ActorID: 37, Action: "approve", CreatedAt: start})
	if err := store.ScanBusinessMonitor(now); err != nil {
		t.Fatal(err)
	}
	if err := store.ScanBusinessMonitor(now.Add(5 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	items, err := store.BusinessMonitorAlerts(BusinessMonitorQuery{SpaceID: "ops"})
	if err != nil || len(items) != 4 {
		t.Fatalf("wanted four alerts, got %#v: %v", items, err)
	}
	records, err := store.BusinessDeliveries("ops", sub.ID)
	if err != nil || len(records) != 4 {
		t.Fatalf("wanted one delivery per alert, got %d: %v", len(records), err)
	}
	for i, frozen := range []bool{true, false} {
		if err := store.GovernBusinessSpace("ops", domain.BusinessAuditEvent{Target: "ops", Action: "space.state"}, func(p *domain.Project) error { p.BusinessFrozen = frozen; return nil }); err != nil {
			t.Fatal(err)
		}
		if err := store.ScanBusinessMonitor(now.Add(time.Duration(10+i*5) * time.Minute)); err != nil {
			t.Fatal(err)
		}
		open, err := store.BusinessMonitorAlerts(BusinessMonitorQuery{SpaceID: "ops"})
		if err != nil || len(open) != 4 {
			t.Fatalf("frozen=%t alerts=%v err=%v", frozen, open, err)
		}
		messages, err := store.BusinessDeliveries("ops", sub.ID)
		if err != nil || len(messages) != 4 {
			t.Fatalf("false recovery on freeze: %+v %v", messages, err)
		}
	}
	for _, run := range []domain.Run{stalled, waiting, delayed} {
		run.Status = "succeeded"
		for _, node := range run.Nodes {
			node.Status = "succeeded"
		}
		if err := store.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.ApplyBusinessDecision("delayed:1:review:1"); err != nil {
		t.Fatal(err)
	}
	if err := store.ScanBusinessMonitor(now.Add(20 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	recovered, err := store.BusinessMonitorAlerts(BusinessMonitorQuery{Status: "resolved", SpaceID: "ops"})
	if err != nil || len(recovered) != 3 {
		t.Fatalf("wanted three recoveries, got %#v: %v", recovered, err)
	}
}
