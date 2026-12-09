package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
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
	"agentflow/internal/business"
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

func assertWorkStatus(t *testing.T, handler http.Handler, user domain.User, method, path string, payload any, want int) {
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
	handler.ServeHTTP(result, req)
	if result.Code != want {
		t.Fatalf("%s %s: status %d, body %s", method, path, result.Code, result.Body.String())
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

	requestJSONAuthed[map[string]any](t, f.handler, f.admin, "PUT", workAPI+"/spaces/"+f.project+"/member",
		map[string]string{"login": f.spare.LoginName, "role": "member"}, 200)
	directory := func(user domain.User) string { return fmt.Sprintf("%s/platform/users/%d/directory", workAPI, user.ID) }
	assertWorkStatus(t, f.handler, f.admin, "POST", directory(f.reviewer), map[string]any{"workEmail": "reviewer@example.test"}, 204)
	assertWorkStatus(t, f.handler, f.admin, "POST", directory(f.spare), map[string]any{"workEmail": "reassigned@example.test"}, 204)
	assertWorkStatus(t, f.handler, f.reviewer, "POST", directory(f.reviewer), map[string]any{"workEmail": "other@example.test"}, 403)
	assertWorkStatus(t, f.handler, f.reviewer, "PUT", workAPI+"/profile", map[string]any{"displayName": "验证审批人", "email": "other@example.test", "workEmail": "other@example.test"}, 200)
	assertWorkStatus(t, f.handler, f.admin, "GET", target+"/"+channel.ID+"/recipients", nil, 404)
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
		if strings.HasSuffix(req.URL.Path, "/batch_get_id") {
			var lookup struct{ Emails []string }
			if err := json.NewDecoder(req.Body).Decode(&lookup); err != nil || len(lookup.Emails) != 1 {
				t.Fatalf("invalid directory request: %+v, %v", lookup, err)
			}
			who := map[string]string{"reviewer@example.test": "ou_reviewer", "reassigned@example.test": "ou_reassigned"}[lookup.Emails[0]]
			if who == "" {
				t.Fatalf("unexpected work contact %q", lookup.Emails[0])
			}
			reply := fmt.Sprintf(`{"code":0,"data":{"user_list":[{"email":%q,"user_id":%q}]}}`, lookup.Emails[0], who)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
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
	assertWorkStatus(t, f.handler, f.admin, "POST", workAPI+"/runs/"+f.oldRun+"/assignment", map[string]any{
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

func TestBusinessChannelStatusAndPersonalTest(t *testing.T) {
	f := seedWorkQueries(t)
	base := workAPI + "/platform/notification-channels"
	saved := requestJSONAuthed[domain.BusinessNotificationChannel](t, f.handler, f.admin, "POST", base, map[string]any{
		"name": "飞书私聊", "kind": business.FeishuDirect, "spaces": []string{},
		"credential": map[string]string{"appId": "cli_fixture", "secret": "synthetic-test-key"},
	}, 200)
	target := base + "/" + saved.ID
	requestJSONAuthed[any](t, f.handler, f.reviewer, "POST", target+"/status", map[string]bool{"disabled": true}, 403)
	assertWorkStatus(t, f.handler, f.admin, "POST", target+"/status", map[string]bool{"disabled": true}, 204)
	requestJSONAuthed[any](t, f.handler, f.admin, "POST", target+"/test", map[string]string{"text": "测试"}, 409)
	edit := map[string]any{"id": saved.ID, "kind": saved.Kind, "name": "飞书通知", "spaces": []string{}, "disabled": false}
	requestJSONAuthed[any](t, f.handler, f.admin, "POST", base, edit, 400)
	delete(edit, "disabled")
	updated := requestJSONAuthed[domain.BusinessNotificationChannel](t, f.handler, f.admin, "POST", base, edit, 200)
	if !updated.Disabled {
		t.Fatal("configuration edit enabled a paused channel")
	}
	assertWorkStatus(t, f.handler, f.admin, "POST", target+"/status", map[string]bool{"disabled": false}, 204)
	requestJSONAuthed[any](t, f.handler, f.admin, "POST", target+"/test", map[string]string{"text": "  "}, 400)
	requestJSONAuthed[any](t, f.handler, f.reviewer, "POST", target+"/test", map[string]string{"text": "测试"}, 403)
	missing := requestJSONAuthed[business.ChannelDelivery](t, f.handler, f.admin, "POST", target+"/test", map[string]string{"text": "测试"}, 200)
	if missing.Status != "failed" || !strings.Contains(missing.Reason, "工作联系方式") {
		t.Fatalf("missing work contact must stop sending: %+v", missing)
	}
	group := requestJSONAuthed[domain.BusinessNotificationChannel](t, f.handler, f.admin, "POST", base, map[string]any{
		"name": "群通知", "kind": business.WeComGroup, "spaces": []string{},
		"credential": map[string]string{"target": "synthetic-test-key"},
	}, 200)
	requestJSONAuthed[any](t, f.handler, f.admin, "POST", base+"/"+group.ID+"/test", map[string]string{"text": "测试"}, 400)

	assertWorkStatus(t, f.handler, f.admin, "POST", fmt.Sprintf("%s/platform/users/%d/directory", workAPI, f.admin.ID),
		map[string]string{"workEmail": "admin@example.test"}, 204)
	stored, err := f.store.BusinessNotificationChannel(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	const message = "测试只发自己"
	sent := false
	client := &http.Client{Transport: gitTokenTestTransport(func(req *http.Request) (*http.Response, error) {
		reply := `{"code":0}`
		switch req.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			reply = `{"code":0,"tenant_access_token":"fixture"}`
		case "/open-apis/contact/v3/users/batch_get_id":
			raw, _ := io.ReadAll(req.Body)
			if !strings.Contains(string(raw), `["admin@example.test"]`) {
				t.Fatalf("expected lookup for the acting admin, got %s", raw)
			}
			reply = `{"code":0,"data":{"user_list":[{"email":"admin@example.test","user_id":"ou_admin"}]}}`
		case "/open-apis/im/v1/messages":
			raw, _ := io.ReadAll(req.Body)
			if !strings.Contains(string(raw), `"receive_id":"ou_admin"`) ||
				!strings.Contains(string(raw), `"msg_type":"text"`) || !strings.Contains(string(raw), message) {
				t.Fatalf("unexpected self-test payload: %s", raw)
			}
			sent = true
		default:
			t.Fatalf("unexpected provider endpoint %s", req.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}
	h := &businessOutboundHandlers{deps: &deps{repo: f.store}}
	if res := h.sendChannelTest(context.Background(), client, stored, f.admin.ID, message); res.Status != "sent" || !sent {
		t.Fatalf("personal trial failed: %+v", res)
	}
}

func TestBusinessNotificationMaintenanceKeepsDeliveryHistory(t *testing.T) {
	f := seedWorkQueries(t)
	channels := workAPI + "/platform/notification-channels"
	outbound := workAPI + "/spaces/" + f.project + "/outbound"
	type check struct {
		Duplicate bool
		Message   string
		Conflicts map[string]string
	}
	channelData := map[string]any{"name": "目录通知", "kind": "wecom_group", "spaces": []string{f.project}, "credential": map[string]string{"target": "synthetic-maintenance"}}
	channel := requestJSONAuthed[domain.BusinessNotificationChannel](t, f.handler, f.admin, "POST", channels, channelData, 200)
	channelConflict := requestJSONAuthed[check](t, f.handler, f.admin, "POST", channels+"/check", map[string]string{"name": " 目录通知 "}, 200)
	if !channelConflict.Duplicate || !strings.Contains(channelConflict.Message, "更换渠道名称") {
		t.Fatalf("imprecise channel conflict: %+v", channelConflict)
	}
	savedChannelConflict := requestJSONAuthed[struct{ Error string }](t, f.handler, f.admin, "POST", channels, channelData, 409)
	if savedChannelConflict.Error != channelConflict.Message {
		t.Fatalf("channel check and save differ: %+v, %+v", channelConflict, savedChannelConflict)
	}
	target := channels + "/" + channel.ID
	assertWorkStatus(t, f.handler, f.admin, "DELETE", target, nil, 409)

	subData := map[string]any{"name": "完成通知", "channelId": channel.ID, "events": []string{"run.succeeded", "run.failed"}}
	sub := requestJSONAuthed[domain.BusinessSubscription](t, f.handler, f.admin, "POST", outbound, subData, 201)
	for _, tc := range []struct {
		caseName, name string
		events         []string
		conflictKeys   []string
	}{
		{"same name", "完成通知", []string{"run.failed"}, []string{"name"}},
		{"same delivery", "其他名称", []string{"run.failed", "run.succeeded"}, []string{"delivery"}},
		{"both", "完成通知", []string{"run.succeeded", "run.failed"}, []string{"name", "delivery"}},
	} {
		t.Run(tc.caseName, func(t *testing.T) {
			payload := map[string]any{"name": tc.name, "channelId": channel.ID, "events": tc.events}
			result := requestJSONAuthed[check](t, f.handler, f.admin, "POST", outbound+"/check", payload, 200)
			if !result.Duplicate || len(result.Conflicts) != len(tc.conflictKeys) {
				t.Fatalf("unexpected conflict: %+v", result)
			}
			rejected := requestJSONAuthed[struct {
				Error     string
				Conflicts map[string]string
			}](t, f.handler, f.admin, "POST", outbound, payload, 409)
			if rejected.Error != result.Message || len(rejected.Conflicts) != len(result.Conflicts) {
				t.Fatalf("precheck and save differ: %+v, %+v", result, rejected)
			}
			for _, key := range tc.conflictKeys {
				if result.Conflicts[key] == "" || rejected.Conflicts[key] != result.Conflicts[key] {
					t.Errorf("%s message not preserved: %+v / %+v", key, result, rejected)
				}
			}
		})
	}
	excludeSelf := requestJSONAuthed[check](t, f.handler, f.admin, "POST", outbound+"/check",
		map[string]any{"id": sub.ID, "name": sub.Name, "channelId": channel.ID, "events": sub.Events}, 200)
	if excludeSelf.Duplicate || len(excludeSelf.Conflicts) != 0 {
		t.Fatalf("editing the current setting must not conflict: %+v", excludeSelf)
	}
	assertWorkStatus(t, f.handler, f.admin, "DELETE", outbound+"/"+sub.ID, nil, 409)
	now := time.Now().UTC()
	if err := f.store.CreateBusinessTestDelivery(domain.BusinessDelivery{ID: "kept-notification", SubscriptionID: sub.ID, ProjectID: f.project,
		ChannelID: &channel.ID, Status: "pending", Event: "run.succeeded", CreatedAt: now, DueAt: now}); err != nil {
		t.Fatal(err)
	}
	assertWorkStatus(t, f.handler, f.admin, "POST", outbound+"/"+sub.ID+"/pause", map[string]any{}, 202)
	assertWorkStatus(t, f.handler, f.admin, "DELETE", outbound+"/"+sub.ID, nil, 204)
	list := requestJSONAuthed[[]domain.BusinessSubscription](t, f.handler, f.admin, "GET", outbound, nil, 200)
	if len(list) != 0 {
		t.Fatalf("deleted subscription remains listed: %v", list)
	}
	assertWorkStatus(t, f.handler, f.admin, "POST", target+"/status", map[string]bool{"disabled": true}, 204)
	assertWorkStatus(t, f.handler, f.admin, "DELETE", target, nil, 204)
	ch := requestJSONAuthed[[]domain.BusinessNotificationChannel](t, f.handler, f.admin, "GET", channels, nil, 200)
	if len(ch) != 0 {
		t.Fatalf("deleted channel remains listed: %v", ch)
	}
	history := requestJSONAuthed[struct {
		Items []struct {
			ChannelName, Status string
			CanRetry            bool
		}
	}](t, f.handler, f.admin, "GET", outbound+"/deliveries", nil, 200)
	if len(history.Items) != 1 || history.Items[0].ChannelName != "目录通知" || history.Items[0].Status != "skipped" || history.Items[0].CanRetry {
		t.Fatalf("delivery history changed unexpectedly: %+v", history)
	}
	newChannel := requestJSONAuthed[domain.BusinessNotificationChannel](t, f.handler, f.admin, "POST", channels, channelData, 200)
	subData["channelId"] = newChannel.ID
	requestJSONAuthed[any](t, f.handler, f.admin, "POST", outbound, subData, 201)
}
