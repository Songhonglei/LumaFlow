package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestWorkWebhookAuthorizationAndRevocation(t *testing.T) {
	t.Setenv("LUMAFLOW_ENABLED", "1")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "webhook-regression-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	h := New(store, engine.New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	makeUser := func(name string) domain.User {
		t.Helper()
		if err := store.PutUser(domain.User{LoginName: name}); err != nil {
			t.Fatal(err)
		}
		user, _ := store.UserByLoginName(name)
		return user
	}
	owner, reviewer, outsider := makeUser("webhook-owner"), makeUser("webhook-reviewer"), makeUser("webhook-outsider")
	call := func(user domain.User, method, path string, body any, status int) map[string]any {
		t.Helper()
		return requestJSONAuthed[map[string]any](t, h, user, method, workAPI+path, body, status)
	}
	project := call(owner, http.MethodPost, "/spaces", map[string]string{"name": "财务"}, 201)["id"].(string)
	other := call(outsider, http.MethodPost, "/spaces", map[string]string{"name": "其他空间"}, 201)["id"].(string)
	space := "/spaces/" + project
	call(owner, http.MethodPut, space+"/member", map[string]string{"login": reviewer.LoginName, "role": "member"}, 200)

	flow := requestJSONAuthed[domain.BusinessFlow](t, h, owner, http.MethodPost, workAPI+"/flows", domain.BusinessFlow{
		ProjectID: project, Name: "材料审批",
		Fields: []domain.BusinessField{{Key: "material", Label: "材料", Type: "text", Required: true}},
		Nodes:  []domain.BusinessNode{{ID: "review", Name: "复核", Type: "approval", Assignee: reviewer.ID}},
	}, 200)
	release := requestJSONAuthed[domain.BusinessRelease](t, h, owner, http.MethodPost,
		workAPI+"/flows/"+flow.ID+"/publish", map[string]int{"revision": flow.Revision}, 200)
	newHook := map[string]string{"name": "合成发起系统", "releaseId": release.ID}
	hooks := space + "/webhooks"
	call(reviewer, http.MethodGet, hooks, nil, 403)
	call(reviewer, http.MethodPost, hooks, newHook, 403)
	call(outsider, http.MethodPost, "/spaces/"+other+"/webhooks", newHook, 400)
	call(owner, http.MethodPost, hooks, map[string]string{"name": "缺少发布版本"}, 400)
	created := call(owner, http.MethodPost, hooks, newHook, 201)
	id, token := created["id"].(string), created["token"].(string)
	list := requestJSONAuthed[[]map[string]any](t, h, owner, http.MethodGet, workAPI+hooks, nil, 200)
	if len(list) != 1 || list[0]["id"] != id || list[0]["token"] != nil || list[0]["secretHash"] != nil {
		t.Fatal("unexpected webhook listing or credentials exposed")
	}
	endpoint := workAPI + "/webhooks/" + id
	send := func(method, path, credential, key, body string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+credential)
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d, wanted %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
	}
	input := `{"input":{"material":"合成资料"}}`
	send(http.MethodPost, endpoint, "lfwh_wrong", "1", input, 401)
	send(http.MethodPost, workAPI+"/webhooks/unknown", token, "1", input, 401)
	send(http.MethodGet, workAPI+"/session", token, "", "", 401)
	send(http.MethodPost, endpoint, token, "", input, 400)
	send(http.MethodPost, endpoint, token, "1", `{"input":null}`, 400)
	send(http.MethodPost, endpoint, token, "1", `{"input":{}}`, 400)
	send(http.MethodPost, endpoint, token, "1", input+strings.Repeat(" ", 180*1024), 413)

	run := domain.BusinessRun{ID: "accepted-one", ProjectID: project, WebhookID: id, ReleaseID: release.ID, OwnerID: owner.ID,
		RequestKey: workHash("webhook/" + id + "/1"), RequestHash: workHash(release.ID + ":" + `{"material":"合成资料"}`)}
	if _, err := store.ReserveBusinessRun(run, release.Definition); err != nil {
		t.Fatal(err)
	}
	run.ID = "duplicate"
	saved, err := store.ReserveBusinessRun(run, release.Definition)
	if err != nil || saved.ID != "accepted-one" {
		t.Fatalf("unexpected duplicate reservation: %s, %v", saved.ID, err)
	}
	send(http.MethodPost, endpoint, token, "1", `{"input":{"material":"变更资料"}}`, 409)
	call(outsider, http.MethodPost, "/spaces/"+other+"/webhooks/"+id+"/disable", map[string]any{}, 404)
	sendDisable := func() {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, workAPI+hooks+"/"+id+"/disable", strings.NewReader("{}"))
		req.Header.Set("Origin", "http://"+req.Host)
		user, err := auth.NewClientFromEnv().SignUser(&auth.User{ID: owner.ID, LoginName: owner.LoginName, AuthTime: time.Now().UTC()})
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: authCookieName, Value: user})
		response := httptest.NewRecorder()
		h.ServeHTTP(response, req)
		if response.Code != 204 {
			t.Fatalf("disable returned %d", response.Code)
		}
	}
	sendDisable()
	sendDisable()
	send(http.MethodPost, endpoint, token, "new-event", input, 410)
	if _, err := store.ReserveBusinessRun(run, release.Definition); !errors.Is(err, repo.ErrBusinessWebhookDisabled) {
		t.Fatalf("revocation check at reservation: %v", err)
	}
	if _, err := store.BusinessRun("accepted-one"); err != nil {
		t.Fatal("revocation must preserve previously accepted runs")
	}

	setRole := func(role string) {
		t.Helper()
		call(owner, http.MethodPut, space+"/member", map[string]string{"login": outsider.LoginName, "role": role}, 200)
	}
	setRole("maintainer")
	restricted := call(outsider, http.MethodPost, hooks, newHook, 201)
	setRole("viewer")
	send(http.MethodPost, workAPI+"/webhooks/"+restricted["id"].(string), restricted["token"].(string), "new-event", input, 403)
}
