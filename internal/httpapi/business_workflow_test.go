package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestWorkSharedResourceAuthorizationAndReleaseSnapshots(t *testing.T) {
	t.Setenv("LUMAFLOW_ENABLED", "1")
	t.Setenv("LUMAFLOW_ALLOW_MEMBER_SPACE_CREATION", "1")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "workbench-regression-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")

	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	createUser := func(name, role string) domain.User {
		t.Helper()
		if err := store.PutUser(domain.User{LoginName: name, PlatformRole: role}); err != nil {
			t.Fatal(err)
		}
		user, _ := store.UserByLoginName(name)
		return user
	}
	admin := createUser("work-admin", domain.PlatformRoleAdmin)
	owner := createUser("work-owner", "")
	reviewer := createUser("work-reviewer", "")
	viewer := createUser("work-viewer", "")
	maintainer := createUser("work-maintainer", "")
	outsider := createUser("work-outsider", "")
	h := New(store, engine.New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	call := func(user domain.User, method, endpoint string, body any, code int) map[string]any {
		t.Helper()
		return requestJSONAuthed[map[string]any](t, h, user, method, workAPI+endpoint, body, code)
	}
	project := call(owner, http.MethodPost, "/spaces", map[string]string{"name": "财务"}, 201)["id"].(string)
	otherProject := call(outsider, http.MethodPost, "/spaces", map[string]string{"name": "外部"}, 201)["id"].(string)
	space := "/spaces/" + project
	call(owner, http.MethodPut, space+"/member", map[string]string{"login": reviewer.LoginName, "role": "member"}, 200)
	call(owner, http.MethodPut, space+"/member", map[string]string{"login": viewer.LoginName, "role": "viewer"}, 200)
	call(owner, http.MethodPut, space+"/member", map[string]string{"login": maintainer.LoginName, "role": "maintainer"}, 200)
	call(outsider, http.MethodGet, space+"/catalog", nil, 403)
	requestJSONAuthed[[]domain.BusinessFlow](t, h, reviewer, http.MethodGet, workAPI+"/flows?projectId="+project, nil, 200)
	catalog := call(maintainer, http.MethodGet, space+"/catalog", nil, 200)
	memberRoles := map[string]string{}
	for _, item := range catalog["workspaceMembers"].([]any) {
		user := item.(map[string]any)
		memberRoles[user["name"].(string)] = user["role"].(string)
	}
	if len(memberRoles) != 4 || memberRoles[owner.LoginName] != "owner" ||
		memberRoles[maintainer.LoginName] != "maintainer" || memberRoles[reviewer.LoginName] != "member" ||
		memberRoles[viewer.LoginName] != "viewer" || catalog["canManageMembers"] != false {
		t.Fatalf("unexpected workspace roles: %v (canManageMembers=%v)", memberRoles, catalog["canManageMembers"])
	}
	for _, item := range catalog["members"].([]any) {
		if item.(map[string]any)["name"] == viewer.LoginName {
			t.Fatal("viewer must not be available for approval")
		}
	}
	call(admin, http.MethodGet, "/platform/resources", nil, 200)
	call(owner, http.MethodGet, "/platform/resources", nil, 403)

	shared := domain.BusinessSharedResource{
		Name: "材料查询", Kind: "api", Scope: "selected", Projects: []string{project, project},
		Defaults:   map[string]any{"region": "default", "enabled": true},
		Connection: domain.BusinessConnection{Endpoint: "https://materials.example.test/lookup", Method: "POST"},
	}
	call(owner, http.MethodPost, "/platform/resources", shared, 403)
	res := requestJSONAuthed[domain.BusinessSharedResource](t, h, admin, http.MethodPost, workAPI+"/platform/resources", shared, 200)
	if len(res.Projects) != 1 || res.Projects[0] != project || res.Revision != 1 {
		t.Fatalf("unexpected grant %+v", res)
	}
	change := func(action string, revision int, overrides map[string]any, code int) {
		t.Helper()
		call(owner, http.MethodPost, space+"/resources/shared", map[string]any{
			"id": res.ID, "action": action, "revision": revision, "overrides": overrides,
		}, code)
	}
	call(outsider, http.MethodPost, "/spaces/"+otherProject+"/resources/shared", map[string]string{"id": res.ID, "action": "enable"}, 409)
	call(reviewer, http.MethodPost, space+"/resources/shared", map[string]string{"id": res.ID, "action": "enable"}, 403)
	call(owner, http.MethodGet, space+"/resources", nil, 200)
	change("configure", 1, map[string]any{"region": "workspace"}, 409)
	change("enable", 0, nil, 200)
	change("configure", 1, map[string]any{"enabled": "false"}, 409)
	change("configure", 1, map[string]any{"region": "workspace"}, 200)
	call(owner, http.MethodGet, space+"/resources", nil, 200)
	call(owner, http.MethodGet, space+"/catalog", nil, 200)

	flow := domain.BusinessFlow{
		ProjectID: project, Name: "材料审核", CreatedBy: admin.ID, OwnerID: admin.ID,
		Fields: []domain.BusinessField{{Key: "materials", Label: "材料说明", Type: "text", Required: true}},
		Nodes: []domain.BusinessNode{
			{ID: "lookup", Name: "查询", Type: "api", Config: res.ID, Mapping: map[string]string{"text": "input.materials"}},
			{ID: "review", Name: "复核", Type: "approval", After: []string{"lookup"}},
		},
	}
	save := func(flow domain.BusinessFlow) domain.BusinessFlow {
		t.Helper()
		return requestJSONAuthed[domain.BusinessFlow](t, h, owner, http.MethodPost, workAPI+"/flows", flow, 200)
	}
	flow = save(flow)
	checkFlowList := func(version, publishedRevision int) {
		t.Helper()
		items := requestJSONAuthed[[]repo.BusinessFlowOverview](t, h, owner, http.MethodGet, workAPI+"/flows?projectId="+project, nil, 200)
		if len(items) != 1 || items[0].CreatedBy != owner.ID || items[0].OwnerID != owner.ID || items[0].OwnerName != owner.LoginName ||
			items[0].Version != version || items[0].Revision != flow.Revision || items[0].PublishedRevision != publishedRevision {
			t.Fatalf("unexpected flow overview: %+v", items)
		}
	}
	checkFlowList(0, 0)
	publishURL := "/flows/" + flow.ID + "/publish"
	missingApprover := call(owner, http.MethodPost, publishURL, map[string]int{"revision": flow.Revision}, 400)
	if !strings.Contains(missingApprover["error"].(string), "审批人") {
		t.Fatalf("missing approval error: %v", missingApprover)
	}
	flow.Nodes[1].Assignee = reviewer.ID
	firstRevision := flow.Revision
	flow = save(flow)
	call(owner, http.MethodPost, publishURL, map[string]int{"revision": firstRevision}, 409)
	publish := func() domain.BusinessRelease {
		t.Helper()
		return requestJSONAuthed[domain.BusinessRelease](t, h, owner, http.MethodPost, workAPI+publishURL, map[string]int{"revision": flow.Revision}, 200)
	}
	first := publish()
	if again := publish(); first.Number != 1 || again.ID != first.ID {
		t.Fatalf("publishing the same draft was not idempotent: %v %v", first.ID, again.ID)
	}
	change("configure", 1, nil, 200)
	second := publish()
	if second.Number != 2 {
		t.Fatalf("clearing a workspace override must create a new release: %+v", second)
	}
	checkFlowList(2, flow.Revision)
	flow.Name += "（草稿）"
	flow.CreatedBy, flow.OwnerID = maintainer.ID, maintainer.ID
	flow = requestJSONAuthed[domain.BusinessFlow](t, h, owner, http.MethodPost, workAPI+"/flows", flow, 200)
	checkFlowList(2, second.Definition.Revision)
	for _, value := range []struct{ id, region string }{{first.ID, "workspace"}, {second.ID, "default"}} {
		release, err := store.BusinessRelease(value.id)
		if err != nil {
			t.Fatal(err)
		}
		line, _, _ := strings.Cut(release.Workflow.Nodes[0].Script, "\n")
		encoded, err := strconv.Unquote(strings.TrimPrefix(line, "config_b64 = "))
		if err != nil {
			t.Fatal(err)
		}
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		var config struct{ Defaults map[string]any }
		if err := json.Unmarshal(data, &config); err != nil || config.Defaults["region"] != value.region {
			t.Fatalf("release %s effective parameters = %v, %v", value.id, config.Defaults, err)
		}
	}
	app := call(owner, http.MethodPost, "/apps", domain.BusinessApp{
		ProjectID: project, Name: "工作台", Flows: []string{flow.ID}, Columns: []string{"field:materials", "field:materials", "invalid"},
	}, 200)
	appID := app["id"].(string)
	if columns := app["columns"].([]any); len(columns) != 1 || columns[0] != "field:materials" {
		t.Fatalf("unexpected app columns %v", columns)
	}
	call(reviewer, http.MethodGet, "/apps/"+appID+"/workflows", nil, 200)
	call(outsider, http.MethodGet, "/apps/"+appID+"/workflows", nil, 403)

	run := domain.BusinessRun{
		ID: "review-run", ProjectID: project, AppID: appID, ReleaseID: first.ID, OwnerID: owner.ID,
		RequestKey: "review-key", RequestHash: "review-request", Attempt: 1, Input: map[string]any{"materials": "合成资料"},
	}
	if _, err := store.ReserveBusinessRun(run, first.Definition, 0); err != nil {
		t.Fatal(err)
	}
	again, err := store.ReserveBusinessRun(run, first.Definition, 0)
	if err != nil || again.ID != run.ID {
		t.Fatalf("reused request did not return the original run: %s, %v", again.ID, err)
	}
	if err := store.PutRun(domain.Run{
		ID: run.EngineID(), WorkflowID: first.ID, Status: "waiting",
		Nodes: map[string]*domain.NodeRun{
			"lookup": {NodeID: "lookup", Status: "succeeded", Attempt: 1},
			"review": {NodeID: "review", Status: "waiting_approval", Attempt: 1},
		},
		Artifacts: []domain.Artifact{
			{ID: "result", RunID: run.EngineID(), NodeID: "lookup", Name: "lookup-result", Content: `{"count":1}`},
			{ID: "private", RunID: run.EngineID(), NodeID: "lookup", Name: "internal-log", Content: `{"private":true}`},
		},
	}); err != nil {
		t.Fatal(err)
	}
	runURL := "/runs/" + run.ID
	detail := call(reviewer, http.MethodGet, runURL, nil, 200)
	if detail["canReview"] != true || detail["version"] != float64(1) || len(detail["evidence"].([]any)) != 1 {
		t.Fatalf("unexpected reviewer detail: %+v", detail)
	}
	if result := call(reviewer, http.MethodGet, runURL+"/evidence/result?attempt=1", nil, 200); result["count"] != float64(1) {
		t.Fatalf("unexpected evidence: %+v", result)
	}
	call(viewer, http.MethodGet, runURL, nil, 404)
	call(reviewer, http.MethodGet, runURL+"/evidence/private?attempt=1", nil, 404)
	call(reviewer, http.MethodGet, runURL+"/evidence/result?attempt=2", nil, 404)
	call(owner, http.MethodPost, runURL+"/decision", map[string]any{"nodeId": "review", "action": "approve"}, 403)
	call(reviewer, http.MethodPost, runURL+"/decision", map[string]any{"nodeId": "review", "action": "return"}, 400)
	call(reviewer, http.MethodPost, runURL+"/decision", map[string]any{"nodeId": "review", "action": "approve", "attempt": 2}, 409)
	call(reviewer, http.MethodPost, runURL+"/resubmit", nil, 403)
	call(reviewer, http.MethodPost, runURL+"/retry", nil, 403)
	call(owner, http.MethodPost, runURL+"/retry", nil, 409)
	call(reviewer, http.MethodPost, runURL+"/cancel", nil, 403)
	queue := requestJSONAuthed[[]map[string]any](t, h, reviewer, http.MethodGet, workAPI+"/runs?projectId="+project+"&appId="+appID, nil, 200)
	if len(queue) != 1 || queue[0]["id"] != run.ID || queue[0]["canReview"] != true {
		t.Fatalf("unexpected reviewer queue: %+v", queue)
	}

	res.Projects = []string{otherProject}
	call(admin, http.MethodPost, "/platform/resources", res, 200)
	change("enable", 0, nil, 409)
	call(owner, http.MethodGet, space+"/resources", nil, 200)
	_, err = store.ReserveBusinessRun(domain.BusinessRun{
		ID: "revoked-run", ProjectID: project, AppID: appID, ReleaseID: first.ID, OwnerID: owner.ID,
		RequestKey: "revoked-key", RequestHash: "revoked-request", Attempt: 1,
	}, first.Definition, 0)
	if !errors.Is(err, repo.ErrBusinessResource) {
		t.Fatalf("revoked resource must block new runs: %v", err)
	}
	if historical, err := store.BusinessRelease(first.ID); err != nil || historical.Definition.Name != "材料审核" {
		t.Fatalf("revocation lost historical release: %+v, %v", historical, err)
	}
}
