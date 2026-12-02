package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/business"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestBusinessCandidateTemplateAndSubflowAccess(t *testing.T) {
	t.Setenv("LUMAFLOW_ENABLED", "1")
	t.Setenv("LUMAFLOW_ALLOW_MEMBER_SPACE_CREATION", "1")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "candidate-regression-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	api := New(store, engine.New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	add := func(login string) domain.User {
		t.Helper()
		if err := store.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
		user, _ := store.UserByLoginName(login)
		return user
	}
	owner, reviewer := add("candidate-owner"), add("candidate-reviewer")
	newSpace := func(name string) string {
		return requestJSONAuthed[map[string]any](t, api, owner, "POST", workAPI+"/spaces", map[string]string{"name": name}, 201)["id"].(string)
	}
	source, target := newSpace("源"), newSpace("目标")
	for _, id := range []string{source, target} {
		requestJSONAuthed[map[string]any](t, api, owner, "PUT", workAPI+"/spaces/"+id+"/member", map[string]string{"login": reviewer.LoginName, "role": "member"}, 200)
	}
	save := func(user domain.User, flow domain.BusinessFlow) domain.BusinessFlow {
		return requestJSONAuthed[domain.BusinessFlow](t, api, user, "POST", workAPI+"/flows", flow, 200)
	}
	publish := func(user domain.User, flow domain.BusinessFlow, status int) domain.BusinessRelease {
		return requestJSONAuthed[domain.BusinessRelease](t, api, user, "POST", workAPI+"/flows/"+flow.ID+"/publish",
			map[string]int{"revision": flow.Revision}, status)
	}
	child := save(owner, domain.BusinessFlow{ProjectID: source, Name: "子流程", Nodes: []domain.BusinessNode{
		{ID: "review", Name: "复核", Type: "approval", Assignee: reviewer.ID},
	}})
	pinned := publish(owner, child, 200)
	parent := domain.BusinessFlow{ProjectID: source, Name: "父流程", Nodes: []domain.BusinessNode{
		{ID: "invoke", Name: "调用", Type: "subflow", Config: pinned.ID},
	}}
	plan := publish(owner, save(owner, parent), 200)
	persisted, err := store.BusinessRelease(plan.ID)
	if err != nil || len(persisted.ExecutionDefinition().Nodes) != 3 || persisted.ExecutionDefinition().Nodes[1].Assignee != reviewer.ID {
		t.Fatalf("expected expanded approval in frozen release: %+v %v", persisted, err)
	}
	publish(reviewer, save(reviewer, parent), 400)
	parent.ProjectID = target
	publish(owner, save(owner, parent), 400)

	template := requestJSONAuthed[business.Template](t, api, owner, "GET", workAPI+"/flows/"+child.ID+"/template", nil, 200)
	if template.Nodes[0].Assignee != 0 || template.Nodes[0].Config != "" {
		t.Fatal("template contains source account or resource")
	}
	type templateResponse struct {
		Draft   domain.BusinessFlow
		Missing []string
	}
	path := workAPI + "/spaces/" + target + "/templates"
	preview := requestJSONAuthed[templateResponse](t, api, owner, "POST", path, map[string]any{"template": template, "preview": true}, 200)
	if len(preview.Missing) != 1 {
		t.Fatal("preview must show missing approval assignment")
	}
	if _, err := store.BusinessFlow(preview.Draft.ID); err == nil {
		t.Fatal("preview wrote a draft")
	}
	imported := requestJSONAuthed[templateResponse](t, api, owner, "POST", path, map[string]any{
		"template": template, "mappings": map[string]string{"review": strconv.FormatInt(reviewer.ID, 10)},
	}, 201)
	if len(imported.Missing) != 0 || imported.Draft.Version != 0 || imported.Draft.OwnerID != owner.ID || imported.Draft.ID == child.ID {
		t.Fatalf("invalid imported draft: %+v", imported)
	}
	publish(owner, imported.Draft, 200)
}

func TestBusinessOutboundSignatureAndNoRedirect(t *testing.T) {
	t.Setenv("LUMAFLOW_OUTBOUND_HOSTS", "receiver.example.test")
	if !outboundEndpoint("https://receiver.example.test/receive") || outboundEndpoint("https://elsewhere.example.test/") ||
		outboundEndpoint("https://receiver.example.test/receive?token=forbidden") ||
		outboundEndpoint("https://receiver.example.test@elsewhere.example.test/") {
		t.Fatal("outbound URL scope failed")
	}
	key := "test-key-of-at-least-thirty-two-bytes"
	t.Setenv("LUMAFLOW_OUTBOUND_KEYS", `{"space":{"receiver.example.test":{"fixture":"`+key+`"}}}`)
	if outboundKey("space", "https://receiver.example.test/receive", "fixture") != key ||
		outboundKey("another", "https://receiver.example.test/receive", "fixture") != "" ||
		outboundKey("space", "https://another.example.test/receive", "fixture") != "" {
		t.Fatal("outbound keys must be scoped to the space and receiver")
	}
	now := time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)
	const id = "outbound-fixture"
	var verified, redirected atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/target" {
			redirected.Store(true)
			return
		}
		body, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(key))
		_, _ = mac.Write(append([]byte(r.Header.Get("X-LumaFlow-Timestamp")+"."), body...))
		expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		verified.Store(expected == r.Header.Get("X-LumaFlow-Signature") && r.Header.Get("X-LumaFlow-Event") == id &&
			strings.Contains(string(body), `"type":"approval.waiting"`))
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/target", http.StatusTemporaryRedirect)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = outboundClient.CheckRedirect
	item := domain.BusinessDelivery{ID: id, Event: "approval.waiting", CreatedAt: now}
	if code, failure := sendBusinessDelivery(context.Background(), client, item, server.URL, key, "", now); code != 204 || failure != "" || !verified.Load() {
		t.Fatalf("signed delivery code=%d failure=%s verified=%t", code, failure, verified.Load())
	}
	if code, failure := sendBusinessDelivery(context.Background(), client, item, server.URL+"/redirect", key, "", now); code != 307 || failure == "" || redirected.Load() {
		t.Fatalf("redirect was followed: code=%d failure=%s", code, failure)
	}
}
