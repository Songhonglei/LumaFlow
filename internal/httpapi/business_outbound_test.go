package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestBusinessOutboundRetryKeepsEventIdentity(t *testing.T) {
	t.Setenv("LUMAFLOW_ENABLED", "1")
	t.Setenv("LUMAFLOW_ALLOW_MEMBER_SPACE_CREATION", "1")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "outbound-test-session")
	t.Setenv("AGENTFLOW_PUBLIC_URL", "https://work.example.test")
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	api := New(store, engine.New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	addUser := func(login string) domain.User {
		t.Helper()
		if err := store.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
		user, _ := store.UserByLoginName(login)
		return user
	}
	owner, reviewer := addUser("outbound-owner"), addUser("outbound-reviewer")
	space := requestJSONAuthed[map[string]any](t, api, owner, "POST", workAPI+"/spaces", map[string]string{"name": "回调验收"}, 201)["id"].(string)
	spacePath := workAPI + "/spaces/" + space
	requestJSONAuthed[map[string]any](t, api, owner, "PUT", spacePath+"/member", map[string]string{"login": reviewer.LoginName, "role": "member"}, 200)

	var code atomic.Int32
	code.Store(http.StatusUnprocessableEntity)
	received := make(chan outboundPayload, 3)
	receiver := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var event outboundPayload
		if err := json.NewDecoder(req.Body).Decode(&event); err != nil || req.Header.Get("X-LumaFlow-Event") != event.ID ||
			!strings.HasPrefix(req.Header.Get("X-LumaFlow-Signature"), "sha256=") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- event
		w.WriteHeader(int(code.Load()))
	}))
	defer receiver.Close()
	host := strings.TrimPrefix(receiver.URL, "https://")
	const key = "public-fixture-signing-example-value"
	t.Setenv("LUMAFLOW_OUTBOUND_HOSTS", host)
	t.Setenv("LUMAFLOW_OUTBOUND_KEYS", `{"`+space+`":{"`+host+`":{"example":"`+key+`"}}}`)
	input := map[string]any{"name": "回调", "endpoint": receiver.URL, "keyId": "example", "events": []string{"run.succeeded", "run.succeeded"}}
	prefix := spacePath + "/outbound"
	requestJSONAuthed[map[string]any](t, api, reviewer, "GET", prefix, nil, 403)
	requestJSONAuthed[map[string]any](t, api, owner, "POST", prefix, map[string]string{"name": "坏地址", "endpoint": "https://elsewhere.example.test", "keyId": "example"}, 400)
	sub := requestJSONAuthed[domain.BusinessSubscription](t, api, owner, "POST", prefix, input, 201)
	if sub.CreatedAt.IsZero() || len(sub.Events) != 1 {
		t.Fatalf("unexpected subscription: %#v", sub)
	}
	list := requestJSONAuthed[[]domain.BusinessSubscription](t, api, owner, "GET", prefix, nil, 200)
	if len(list) != 1 || list[0].ID != sub.ID {
		t.Fatalf("missing subscription: %#v", list)
	}
	path := prefix + "/" + sub.ID
	action := func(method, name, body string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, path+"/"+name, strings.NewReader(body))
		req.Header.Set("Origin", "http://"+req.Host)
		req.Header.Set("Content-Type", "application/json")
		token, err := auth.NewClientFromEnv().SignUser(&auth.User{ID: owner.ID, LoginName: owner.LoginName, AuthTime: time.Now()})
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: status %d, want %d: %s", method, name, rec.Code, want, rec.Body.String())
		}
	}
	records := func() []domain.BusinessDelivery {
		t.Helper()
		return requestJSONAuthed[[]domain.BusinessDelivery](t, api, owner, "GET", path+"/deliveries", nil, 200)
	}
	readEvent := func() outboundPayload {
		t.Helper()
		select {
		case event := <-received:
			return event
		default:
			t.Fatal("receiver did not get event")
			return outboundPayload{}
		}
	}
	h := &businessOutboundHandlers{deps: &deps{repo: store}}
	action("GET", "test", "", 405)
	action("POST", "deliveries", "{}", 405)
	action("POST", "unsupported", "{}", 404)
	action("POST", "test", "{}", 202)
	h.deliverBusinessNotifications(context.Background(), receiver.Client())
	failed := records()
	if len(failed) != 1 || failed[0].Status != "failed" || failed[0].LastCode != 422 || readEvent().Type != "subscription.test" {
		t.Fatalf("failed attempt not recorded: %#v", failed)
	}
	retry := `{"id":"` + failed[0].ID + `"}`
	action("POST", "pause", "{}", 202)
	action("POST", "retry", retry, 409)
	action("POST", "resume", "{}", 202)
	action("POST", "retry", "{", 400)
	action("POST", "retry", retry, 202)
	code.Store(http.StatusNoContent)
	h.deliverBusinessNotifications(context.Background(), receiver.Client())
	sent := records()
	if len(sent) != 1 || sent[0].Status != "sent" || sent[0].ID != failed[0].ID || readEvent().ID != failed[0].ID {
		t.Fatalf("manual retry changed the event: %#v", sent)
	}

	now := time.Now().UTC()
	if err := store.CreateBusinessTestDelivery(domain.BusinessDelivery{
		ID: "terminal", ProjectID: space, SubscriptionID: sub.ID, RunID: "finished-task", FlowID: "flow",
		Event: "run.succeeded", Status: "pending", DueAt: now, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	code.Store(http.StatusServiceUnavailable)
	h.deliverBusinessNotifications(context.Background(), receiver.Client())
	data := readEvent()
	if data.URL != "https://work.example.test/work/?space="+space+"&task=finished-task" || data.FlowID != "flow" {
		t.Fatalf("wrong signed event link: %#v", data)
	}
	pending := records()[0]
	if pending.ID != "terminal" || pending.Status != "pending" || pending.Tries != 1 || !pending.DueAt.After(now) {
		t.Fatalf("retryable response did not schedule a delay: %#v", pending)
	}
}

func TestBusinessPrivateCardRoutesToCurrentAssigneeAfterTransfer(t *testing.T) {
	f := seedWorkQueries(t)
	t.Setenv("AGENTFLOW_PUBLIC_URL", "https://work.example.test")
	target := workAPI + "/platform/notification-channels"
	channel := requestJSONAuthed[domain.BusinessNotificationChannel](t, f.handler, f.admin, "POST", target, map[string]any{
		"name": "飞书私聊", "kind": "feishu_direct", "spaces": []string{f.project},
		"credential": map[string]string{"appId": "cli_fixture", "secret": "synthetic-non-live-fixture"},
	}, 200)
	stored, err := f.store.BusinessNotificationChannel(channel.ID)
	if err != nil || stored.Credential == "" || strings.Contains(stored.Credential, "synthetic") {
		t.Fatalf("credential was not sealed: %v", err)
	}
	call := func(user domain.User, method, path string, payload any, want int) {
		t.Helper()
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(method, path, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://"+req.Host)
		session, err := auth.NewClientFromEnv().SignUser(&auth.User{ID: user.ID, LoginName: user.LoginName, AuthTime: time.Now()})
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: authCookieName, Value: session})
		result := httptest.NewRecorder()
		f.handler.ServeHTTP(result, req)
		if result.Code != want {
			t.Fatalf("%s %s: status %d, body %s", method, path, result.Code, result.Body.String())
		}
	}
	requestJSONAuthed[map[string]any](t, f.handler, f.admin, "PUT", workAPI+"/spaces/"+f.project+"/member",
		map[string]string{"login": f.spare.LoginName, "role": "member"}, 200)
	bind := target + "/" + channel.ID + "/recipients"
	call(f.admin, "PUT", bind, map[string]any{"userId": f.reviewer.ID, "externalId": "ou_reviewer"}, 204)
	call(f.admin, "PUT", bind, map[string]any{"userId": f.spare.ID, "externalId": "ou_reassigned"}, 204)
	call(f.reviewer, "PUT", bind, map[string]any{"userId": f.reviewer.ID, "externalId": "ou_other"}, 403)
	sub := requestJSONAuthed[domain.BusinessSubscription](t, f.handler, f.admin, "POST", workAPI+"/spaces/"+f.project+"/outbound",
		map[string]any{"name": "私聊审批", "channelId": channel.ID, "events": []string{"approval.waiting", "approval.reassigned"}}, 201)
	now := time.Now().UTC()
	newDelivery := func(id string) {
		t.Helper()
		if err := f.store.CreateBusinessTestDelivery(domain.BusinessDelivery{ID: id, SubscriptionID: sub.ID, ProjectID: f.project,
			FlowID: f.flow, RunID: f.oldRun, NodeID: "review", Event: "approval.waiting", Attempt: 1, Status: "pending", DueAt: now, CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	var recipients []string
	transport := gitTokenTestTransport(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "tenant_access_token") {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{\"code\":0,\"tenant_access_token\":\"fixture\"}"))}, nil
		}
		var card struct {
			ID      string `json:"receive_id"`
			Content string
		}
		if err := json.NewDecoder(req.Body).Decode(&card); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(card.Content, "work.example.test") {
			t.Fatal("missing task link")
		}
		recipients = append(recipients, card.ID)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{\"code\":0}"))}, nil
	})
	client := &http.Client{Transport: transport}
	h := &businessOutboundHandlers{deps: &deps{repo: f.store}}
	newDelivery("first-queued")
	h.deliverBusinessNotifications(context.Background(), client)
	newDelivery("old-queued")
	call(f.admin, "POST", workAPI+"/runs/"+f.oldRun+"/assignment", map[string]any{
		"nodeId": "review", "attempt": 1, "nodeAttempt": 1, "assigneeId": f.reviewer.ID, "userId": f.spare.ID, "reason": "测试审批交接",
	}, 204)
	h.deliverBusinessNotifications(context.Background(), client)
	if !slices.Equal(recipients, []string{"ou_reviewer", "ou_reassigned"}) {
		t.Fatalf("recipient routing: %v", recipients)
	}
	rows, err := f.store.BusinessDeliveries(f.project, sub.ID)
	if err != nil || !slices.ContainsFunc(rows, func(item domain.BusinessDelivery) bool { return item.ID == "old-queued" && item.Status == "skipped" }) {
		t.Fatalf("previous queued approval was not skipped: %v %v", rows, err)
	}
}
