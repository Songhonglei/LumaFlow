package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
	"gorm.io/gorm"
)

func TestBusinessOwnerGateAndTrialRetry(t *testing.T) {
	f := seedWorkQueries(t)
	e := engine.New(f.store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := &businessWorkflowHandlers{deps: &deps{repo: f.store, engine: e}}
	api := New(f.store, e, tracker.NewService(), "", "")
	post := func(actor domain.User, path, key, body string, want int) string {
		t.Helper()
		req := authedRequest(t, httptest.NewRequest("POST", workAPI+path, strings.NewReader(body)), actor)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		res := httptest.NewRecorder()
		api.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s got %d %s", path, res.Code, res.Body.String())
		}
		var result struct{ ID string }
		if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.ID
	}
	old, err := f.store.BusinessRun(f.oldRun)
	if err != nil {
		t.Fatal(err)
	}
	payload := fmt.Sprintf(`{"input":{"period":"2026-12-21"},"appId":%q,"releaseId":%q}`, old.AppID, old.ReleaseID)
	id := post(f.reviewer, "/runs", "self", payload, 202)
	if id == "" || id != post(f.reviewer, "/runs", "self", payload, 202) {
		t.Fatal("duplicate run")
	}
	run, err := f.store.BusinessRun(id)
	if err != nil {
		t.Fatal(err)
	}
	var ds []domain.BusinessDecision
	for range 200 {
		ds, err = f.store.BusinessDecisions(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(ds) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(ds) != 1 || ds[0].ActorID != f.reviewer.ID || ds[0].Action != "approve" || !strings.Contains(ds[0].Note, "自动通过") {
		t.Fatalf("missing auto decision: %+v", ds)
	}
	for range 200 {
		h.recoverApprovalBatch(context.Background(), nil)
		current, ok := f.store.RunState(run.EngineID())
		if ok && current.Status == "succeeded" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	current, _ := f.store.RunState(run.EngineID())
	d, err := f.store.BusinessDecision(ds[0].ID)
	if err != nil || !d.Applied || current.Status != "succeeded" {
		t.Fatalf("decision %+v status=%s err=%v", d, current.Status, err)
	}
	var count int64
	if err := f.store.DB.Model(&domain.BusinessAuditEvent{}).Where("target=? AND action=?", id, "task.approval.auto").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("audit count %d err %v", count, err)
	}
	trial := "/flows/" + f.flow + "/test"
	post(f.admin, trial, "trial", `{"input":{}}`, 400)
	for range 2 {
		post(f.admin, trial, "trial", payload, 202)
	}
	post(f.admin, trial, "trial", `{"input":{"period":"2026-12-22"}}`, 409)
	if err := f.store.DB.Model(&domain.BusinessRelease{}).Where("number=0").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("trial count %d err %v", count, err)
	}
	// A webhook owner can start a two-step release. Only their own step
	// auto-approves. A trial with the same definition still needs a human.
	flow := requestJSONAuthed[domain.BusinessFlow](t, api, f.admin, "POST", workAPI+"/flows", domain.BusinessFlow{
		ProjectID: f.project, Name: "两级审批", Nodes: []domain.BusinessNode{
			{ID: "first", Name: "初审", Type: "approval", Assignee: f.admin.ID},
			{ID: "second", Name: "复核", Type: "approval", Assignee: f.reviewer.ID, After: []string{"first"}},
		},
	}, 200)
	release := requestJSONAuthed[domain.BusinessRelease](t, api, f.admin, "POST", workAPI+"/flows/"+flow.ID+"/publish", map[string]int{"revision": flow.Revision}, 200)
	base := "/spaces/" + f.project
	post(f.admin, base+"/schedules", "", fmt.Sprintf(`{"releaseId":%q,"name":"审批定时","cron":"0 8 * * *","timeZone":"UTC"}`, release.ID), 201)
	hook := requestJSONAuthed[map[string]any](t, api, f.admin, "POST", workAPI+base+"/webhooks", map[string]string{"name": "审批入口", "releaseId": release.ID}, 201)
	req := httptest.NewRequest("POST", workAPI+"/webhooks/"+hook["id"].(string), strings.NewReader(`{"input":{}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+hook["token"].(string))
	req.Header.Set("Idempotency-Key", "owner-webhook")
	res := httptest.NewRecorder()
	api.ServeHTTP(res, req)
	var response struct{ ID string }
	if res.Code != 202 || json.Unmarshal(res.Body.Bytes(), &response) != nil || response.ID == "" {
		t.Fatalf("webhook start %d", res.Code)
	}
	wait := func(id, node string) {
		t.Helper()
		for range 250 {
			h.recoverApprovalBatch(context.Background(), nil)
			r, ok := f.store.RunState(domain.BusinessEngineID(id, 1))
			if ok && r.Status == "waiting" && r.Nodes[node] != nil && r.Nodes[node].Status == "waiting_approval" {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("gate %s did not wait", node)
	}
	wait(response.ID, "second")
	details := requestJSONAuthed[struct {
		Decisions []struct{ Automatic, Applied bool }
		CanReview bool
	}](t, api, f.reviewer, "GET", workAPI+"/runs/"+response.ID, nil, 200)
	if !details.CanReview || len(details.Decisions) != 1 || !details.Decisions[0].Automatic || !details.Decisions[0].Applied {
		t.Fatalf("second reviewer: %+v", details)
	}
	post(f.admin, "/runs/"+response.ID+"/cancel", "", `{}`, 202)
	trialID := post(f.admin, "/flows/"+flow.ID+"/test", "manual-trial", `{"input":{}}`, 202)
	wait(trialID, "first")
	manual, err := f.store.BusinessDecisions(trialID)
	if err != nil || len(manual) != 0 {
		t.Fatalf("automatic trial decision: %v %v", manual, err)
	}
	post(f.admin, "/runs/"+trialID+"/cancel", "", `{}`, 202)

}

func TestBusinessDecisionRecoveryRotatesPastBlockedBatch(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	h := businessWorkflowHandlers{deps: &deps{repo: store}}
	stamp := time.Now().UTC().Truncate(time.Second)
	var last string
	for i := 1; i <= 33; i++ {
		rid := fmt.Sprintf("blocked-%02d", i)
		last = rid + ":1:review:1"
		d := domain.BusinessDecision{ID: last, RunID: rid, Attempt: 1, NodeID: "review", ActorID: 1, Action: "approve", CreatedAt: stamp}
		if err := store.DB.Create(&d).Error; err != nil {
			t.Fatal(err)
		}
		status := "cancelled"
		if i == 33 {
			status = "succeeded"
		}
		if err := store.PutRun(domain.Run{ID: domain.BusinessEngineID(rid, 1), Status: status, Nodes: map[string]*domain.NodeRun{"review": {NodeID: "review", Status: status, Attempt: 1}}}); err != nil {
			t.Fatal(err)
		}
	}
	cursor := h.recoverApprovalBatch(context.Background(), nil)
	if cursor == nil {
		t.Fatal("missing cursor")
	}
	if h.recoverApprovalBatch(context.Background(), cursor) != nil {
		t.Fatal("expected end of scan")
	}
	final, err := store.BusinessDecision(last)
	if err != nil || !final.Applied {
		t.Fatalf("last decision not applied: %v", err)
	}
	blocked, err := store.PendingBusinessDecisions()
	if err != nil || len(blocked) != 32 {
		t.Fatalf("blocked decisions lost: %d, %v", len(blocked), err)
	}
}

func TestBusinessRunPageQueryBudget(t *testing.T) {
	f := seedWorkQueries(t)
	var queries atomic.Int64
	if err := f.store.DB.Callback().Query().Before("gorm:query").Register("business:count", func(db *gorm.DB) { queries.Add(1) }); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		filter string
		want   int
	}{{"", 30}, {"&status=waiting", 1}, {"&status=failed", 0}} {
		queries.Store(0)
		page := requestJSONAuthed[struct{ Items []map[string]any }](t, f.handler, f.reviewer, "GET", workAPI+"/runs?projectId="+f.project+"&pageSize=30"+tc.filter, nil, 200)
		t.Logf("filter=%q items=%d queries=%d", tc.filter, len(page.Items), queries.Load())
		if len(page.Items) != tc.want || queries.Load() > 25 {
			t.Fatalf("unexpected list page or query count for %s", tc.filter)
		}
	}
}
