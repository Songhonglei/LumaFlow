package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestBusinessApprovalSuite(t *testing.T) {
	f := seedWorkQueries(t)
	e := engine.New(f.store, runtime.NewManager(filepath.Join(t.TempDir(), "runs")))
	h := businessWorkflowHandlers{deps: &deps{repo: f.store, engine: e}}
	api := New(f.store, e, tracker.NewService(), "", "")
	base := "/spaces/" + f.project
	call := func(actor domain.User, method, path string, body any, expected int) map[string]any {
		t.Helper()
		return requestJSONAuthed[map[string]any](t, api, actor, method, workAPI+path, body, expected)
	}
	for _, u := range []domain.User{f.viewer, f.spare} {
		call(f.admin, "PUT", base+"/member", map[string]any{"login": u.LoginName, "role": "member"}, 200)
	}
	var seq int
	start := func(owner domain.User, mode, source string, ids ...int64) string {
		t.Helper()
		seq++
		n := domain.BusinessNode{ID: "review", Name: "复核", Type: "approval", ApprovalMode: mode, ApprovalSource: source}
		if mode == "all" || mode == "any" {
			n.Assignees = ids
		} else if len(ids) > 0 {
			n.Assignee = ids[0]
		}
		flow := requestJSONAuthed[domain.BusinessFlow](t, api, f.admin, "POST", workAPI+"/flows", domain.BusinessFlow{ProjectID: f.project, Name: fmt.Sprintf("审批测试%d", seq), Nodes: []domain.BusinessNode{n}}, 200)
		release := requestJSONAuthed[domain.BusinessRelease](t, api, f.admin, "POST", workAPI+"/flows/"+flow.ID+"/publish", map[string]int{"revision": flow.Revision}, 200)
		app := call(f.admin, "POST", "/apps", domain.BusinessApp{ProjectID: f.project, Name: flow.Name, Flows: []string{flow.ID}}, 200)
		body, _ := json.Marshal(map[string]any{"releaseId": release.ID, "appId": app["id"], "input": map[string]any{}})
		req := authedRequest(t, httptest.NewRequest("POST", workAPI+"/runs", bytes.NewReader(body)), owner)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", flow.ID)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		var result struct{ ID string }
		if rec.Code != 202 || json.Unmarshal(rec.Body.Bytes(), &result) != nil {
			t.Fatalf("start: %d %s", rec.Code, rec.Body)
		}
		for range 300 {
			state, ok := f.store.RunState(domain.BusinessEngineID(result.ID, 1))
			if ok && state.Status == "waiting" {
				return result.ID
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("not waiting: %s", result.ID)
		return ""
	}
	gate := func(id string) map[string]any {
		return map[string]any{"runId": id, "nodeId": "review", "attempt": 1, "nodeAttempt": 1, "action": "approve"}
	}
	decide := func(who domain.User, id string, status int) map[string]any {
		t.Helper()
		return call(who, "POST", "/runs/"+id+"/decision", gate(id), status)
	}
	check := func(id, status string, count int) {
		t.Helper()
		for range 200 {
			h.recoverApprovalBatch(context.Background(), nil)
			state, _ := f.store.RunState(domain.BusinessEngineID(id, 1))
			ds, err := f.store.BusinessDecisions(id)
			if err == nil && len(ds) == count && state.Status == status {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		ds, _ := f.store.BusinessDecisions(id)
		t.Fatalf("expected %s with %d, decisions=%+v", status, count, ds)
	}
	all := start(f.admin, "all", "", f.admin.ID, f.reviewer.ID, f.viewer.ID)
	check(all, "waiting", 1)
	partialBatch := map[string]any{"action": "approve", "items": []any{gate(all)}}
	partialResult := func() map[string]any {
		return call(f.reviewer, "POST", base+"/decisions", partialBatch, 200)["items"].([]any)[0].(map[string]any)
	}
	if row := partialResult(); row["status"] != "voted" || row["remaining"] != float64(1) || row["action"] != "approve" || row["decidedAt"] == nil {
		t.Fatalf("missing countersignature progress: %v", row)
	}
	decide(f.reviewer, all, 200)
	check(all, "waiting", 2)
	if item := call(f.reviewer, "GET", "/runs/"+all, nil, 200); item["canReview"] != false {
		t.Fatal("duplicate seat")
	}
	if item := call(f.admin, "POST", "/runs/"+all+"/remind", gate(all), 200); item["notified"] != float64(1) {
		t.Fatalf("reminder: %v", item)
	}
	call(f.admin, "POST", "/runs/"+all+"/remind", gate(all), 429)
	notices, err := f.store.BusinessNotifications(f.project, f.viewer.ID, 0, false)
	if err != nil || len(notices) != 1 || notices[0].Status != "reminder" {
		t.Fatalf("reminder %v %v", notices, err)
	}
	decide(f.viewer, all, 200)
	check(all, "succeeded", 3)
	if row := partialResult(); row["status"] != "voted" || row["remaining"] != nil {
		t.Fatalf("stale progress: %v", row)
	}
	call(f.admin, "POST", "/runs/"+all+"/remind", gate(all), 409)
	anyID := start(f.admin, "any", "", f.viewer.ID, f.reviewer.ID)
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, u := range []domain.User{f.viewer, f.reviewer} {
		raw, _ := json.Marshal(gate(anyID))
		req := authedRequest(t, httptest.NewRequest("POST", workAPI+"/runs/"+anyID+"/decision", bytes.NewReader(raw)), u)
		req.Header.Set("Content-Type", "application/json")
		wg.Go(func() { res := httptest.NewRecorder(); api.ServeHTTP(res, req); codes <- res.Code })
	}
	wg.Wait()
	a, b := <-codes, <-codes
	if (a != 200 || b != 409) && (a != 409 || b != 200) {
		t.Fatalf("any: %d %d", a, b)
	}
	check(anyID, "succeeded", 1)
	delegated := start(f.admin, "single", "", f.reviewer.ID)
	call(f.reviewer, "PUT", base+"/delegation", map[string]any{"delegateId": f.reviewer.ID, "endsAt": time.Now().Add(time.Hour)}, 400)
	call(f.reviewer, "PUT", base+"/delegation", map[string]any{"delegateId": f.spare.ID, "endsAt": time.Now().Add(-time.Hour)}, 400)
	workNoContent(t, api, f.reviewer, "PUT", workAPI+base+"/delegation", map[string]any{"delegateId": f.spare.ID, "startsAt": time.Now().Add(time.Hour), "endsAt": time.Now().Add(2 * time.Hour)})
	auth := map[string]any{"delegateId": f.spare.ID, "endsAt": time.Now().UTC().Add(time.Hour)}
	call(f.spare, "GET", "/runs/"+delegated, nil, 404)
	workNoContent(t, api, f.reviewer, "PUT", workAPI+base+"/delegation", auth)
	if item := call(f.spare, "GET", "/runs/"+delegated, nil, 200); item["canReview"] != true {
		t.Fatal("missing proxy access")
	}
	workNoContent(t, api, f.reviewer, "DELETE", workAPI+base+"/delegation", nil)
	decide(f.spare, delegated, 404)
	workNoContent(t, api, f.reviewer, "PUT", workAPI+base+"/delegation", auth)
	decide(f.spare, delegated, 200)
	check(delegated, "succeeded", 1)
	ds, _ := f.store.BusinessDecisions(delegated)
	if ds[0].ActorID != f.spare.ID || ds[0].PrincipalID != f.reviewer.ID {
		t.Fatal("proxy attribution")
	}
	// One human cannot fill two countersignature seats by proxy.
	workNoContent(t, api, f.viewer, "PUT", workAPI+base+"/delegation", auth)
	dual := start(f.admin, "all", "", f.reviewer.ID, f.viewer.ID)
	decide(f.spare, dual, 200)
	decide(f.spare, dual, 200)
	check(dual, "waiting", 1)
	decide(f.viewer, dual, 200)
	check(dual, "succeeded", 2)
	workNoContent(t, api, f.reviewer, "DELETE", workAPI+base+"/delegation", nil)
	workNoContent(t, api, f.viewer, "DELETE", workAPI+base+"/delegation", nil)
	first := start(f.reviewer, "single", "space_owner")
	second := start(f.viewer, "single", "flow_owner")
	batch := map[string]any{"action": "approve", "items": []any{gate(first), gate("missing"), gate(second)}}
	for range 2 {
		resp := call(f.admin, "POST", base+"/decisions", batch, 200)
		items := resp["items"].([]any)
		if len(items) != 3 || items[0].(map[string]any)["status"] == "failed" || items[1].(map[string]any)["status"] != "failed" || items[2].(map[string]any)["status"] == "failed" {
			t.Fatalf("batch: %v", items)
		}
	}
	check(first, "succeeded", 1)
	check(second, "succeeded", 1)
	self := start(f.reviewer, "single", "initiator")
	check(self, "succeeded", 1)
	back := start(f.admin, "all", "", f.reviewer.ID, f.viewer.ID)
	decide(f.reviewer, back, 200)
	ret := gate(back)
	ret["action"] = "return"
	ret["note"] = "补交附件"
	call(f.viewer, "POST", "/runs/"+back+"/decision", ret, 200)
	check(back, "cancelled", 2)
	// No external delivery in tests. Inspect the queue and its send-time eligibility.
	channel := domain.BusinessNotificationChannel{ID: "approvals-private", Kind: "feishu_direct", Name: "审批", Spaces: []string{f.project}}
	if err := f.store.DB.Create(&channel).Error; err != nil {
		t.Fatal(err)
	}
	sub := domain.BusinessSubscription{ID: "seat-notice", ProjectID: f.project, ChannelID: channel.ID, Name: "待审批", Events: []string{"approval.waiting"}}
	if err := f.store.CreateBusinessSubscription(&sub); err != nil {
		t.Fatal(err)
	}
	notify := start(f.admin, "all", "", f.reviewer.ID, f.viewer.ID)
	deliveries, err := f.store.BusinessDeliveries(f.project, sub.ID)
	if err != nil || len(deliveries) != 2 {
		t.Fatalf("delivery count %d %v", len(deliveries), err)
	}
	decide(f.reviewer, notify, 200)
	outbound := businessOutboundHandlers{deps: h.deps}
	for _, entry := range deliveries {
		want := int64(0)
		if entry.RecipientID == f.viewer.ID {
			want = f.viewer.ID
		}
		if got := outbound.currentNotificationApprover(entry); got != want {
			t.Fatalf("eligible recipient got %d want %d", got, want)
		}
	}
	transfer := map[string]any{"nodeId": "review", "nodeAttempt": 1, "attempt": 1, "assigneeId": f.viewer.ID, "userId": f.spare.ID, "reason": "交接"}
	workNoContent(t, api, f.admin, "POST", workAPI+"/runs/"+notify+"/assignment", transfer)
	decide(f.viewer, notify, 404)
	decide(f.spare, notify, 200)
	check(notify, "succeeded", 2)
}
