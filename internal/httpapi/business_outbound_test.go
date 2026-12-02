package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
	h := &businessWorkflowHandlers{deps: &deps{repo: store}}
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
