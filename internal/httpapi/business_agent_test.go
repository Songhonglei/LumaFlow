package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestBusinessAgentCredentialKeepsSpaceAndApprovalScopes(t *testing.T) {
	fixture := seedWorkQueries(t)
	issue := func(user domain.User, space, scope string) struct {
		Token    string
		Metadata domain.APIToken
	} {
		t.Helper()
		return requestJSONAuthed[struct {
			Token    string
			Metadata domain.APIToken
		}](t, fixture.handler, user, http.MethodPost, workAPI+"/agent-tokens",
			map[string]any{"name": "cli scope", "spaceId": space, "workScope": scope, "expiresInDays": 2}, 201)
	}
	reader := issue(fixture.admin, fixture.project, "read")
	reviewer := issue(fixture.reviewer, fixture.project, "approve")
	submitter := issue(fixture.admin, fixture.project, "submit")
	assertWorkStatus(t, fixture.handler, fixture.admin, "POST", workAPI+"/agent-tokens", map[string]any{
		"name": "zero days", "spaceId": fixture.project, "workScope": "read", "expiresInDays": 0,
	}, 400)
	assertWorkStatus(t, fixture.handler, fixture.viewer, "POST", workAPI+"/agent-tokens", map[string]any{
		"name": "viewer write", "spaceId": fixture.project, "workScope": "submit",
	}, 403)
	assertWorkStatus(t, fixture.handler, fixture.viewer, "POST", workAPI+"/agent-tokens", map[string]any{
		"name": "cross-space read", "spaceId": fixture.other, "workScope": "read",
	}, 403)
	bearer := func(token, method, path string, input any, want int) *httptest.ResponseRecorder {
		t.Helper()
		data, _ := json.Marshal(input)
		req := httptest.NewRequest(method, path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec
	}
	identity := bearer(reader.Token, "GET", workAPI+"/agent", nil, 200)
	var account struct {
		Account, Scope, SpaceID, CredentialID string
	}
	if err := json.Unmarshal(identity.Body.Bytes(), &account); err != nil ||
		account.Account != fixture.admin.LoginName || account.Scope != "read" ||
		account.SpaceID != fixture.project || account.CredentialID != reader.Metadata.ID {
		t.Fatalf("unexpected scoped identity: %+v, %v", account, err)
	}
	personal := requestJSONAuthed[map[string]any](t, fixture.handler, fixture.admin, "GET", workAPI+"/agent", nil, 200)
	if personal["scope"] != "personal" || personal["credentialId"] != nil {
		t.Fatalf("unexpected interactive scope: %+v", personal)
	}
	data := bearer(reader.Token, "GET", workAPI+"/spaces", nil, 200).Body.String()
	if strings.Contains(data, fixture.other) || !strings.Contains(data, fixture.project) {
		t.Fatalf("scoped spaces leaked: %s", data)
	}
	bearer(reader.Token, "GET", workAPI+"/runs?projectId="+fixture.other, nil, 403)
	bearer(reader.Token, "GET", workAPI+"/platform/users", nil, 403)
	bearer(reader.Token, "GET", "/api/projects", nil, 403)
	bearer(reader.Token, "POST", workAPI+"/runs", map[string]any{}, 403)
	bearer(reviewer.Token, "POST", workAPI+"/runs", map[string]any{}, 403)
	seed, err := fixture.store.BusinessRun(fixture.oldRun)
	if err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{"appId": seed.AppID, "releaseId": seed.ReleaseID, "input": map[string]string{"period": "2026-11-30"}}
	// Submission is authorized, so the request reaches the idempotency check.
	bearer(submitter.Token, "POST", workAPI+"/runs", payload, 400)
	if err := fixture.store.DB.Model(&domain.APIToken{}).Where("id = ?", submitter.Metadata.ID).
		Update("expires_at", time.Now().UTC().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	bearer(submitter.Token, "GET", workAPI+"/agent", nil, 401)
	decision := map[string]any{"action": "approve", "nodeId": "review", "attempt": 1, "nodeAttempt": 1}
	target := workAPI + "/runs/" + fixture.oldRun + "/decision"
	bearer(reader.Token, "POST", target, decision, 403)
	executed := bearer(reviewer.Token, "POST", target, decision, 200)
	if !strings.Contains(executed.Body.String(), `"applied":true`) {
		t.Fatalf("approval not applied: %s", executed.Body.String())
	}
	requestJSONAuthed[map[string]bool](t, fixture.handler, fixture.reviewer, "DELETE", workAPI+"/agent-tokens/"+reviewer.Metadata.ID, nil, 200)
	bearer(reviewer.Token, "GET", workAPI+"/agent", nil, 401)
}
