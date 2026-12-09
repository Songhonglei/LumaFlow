package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func workNoContent(t *testing.T, h http.Handler, user domain.User, method, url string, body any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := authedRequest(t, httptest.NewRequest(method, url, bytes.NewReader(raw)), user)
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	h.ServeHTTP(response, req)
	if response.Code != 204 {
		t.Fatalf("%s %s: want 204, got %d: %s", method, url, response.Code, response.Body.String())
	}
}

func TestWorkGovernanceRoleBoundaries(t *testing.T) {
	t.Setenv("LUMAFLOW_ENABLED", "1")
	t.Setenv("LUMAFLOW_ALLOW_MEMBER_SPACE_CREATION", "0")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "workbench-regression-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	add := func(login, role string) domain.User {
		t.Helper()
		if err := store.PutUser(domain.User{LoginName: login, PlatformRole: role}); err != nil {
			t.Fatal(err)
		}
		user, _ := store.UserByLoginName(login)
		return user
	}
	owner := add("govern-owner", "admin")
	platform := add("govern-platform", "admin")
	designer := add("govern-designer", "")
	manager := add("govern-manager", "")
	assignee := add("govern-assignee", "")
	replacement := add("govern-replacement", "")
	h := New(store, engine.New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	call := func(user domain.User, method, path string, body any, status int) map[string]any {
		t.Helper()
		if status == 204 {
			workNoContent(t, h, user, method, workAPI+path, body)
			return nil
		}
		return requestJSONAuthed[map[string]any](t, h, user, method, workAPI+path, body, status)
	}
	call(designer, "POST", "/spaces", map[string]string{"name": "不应创建"}, 403)
	project := call(owner, "POST", "/spaces", map[string]string{"name": "治理测试"}, 201)["id"].(string)
	space := "/spaces/" + project
	query := "/flows?projectId=" + project
	setMember := func(actor, user domain.User, role string, status int) {
		t.Helper()
		call(actor, "PUT", space+"/member", map[string]string{"login": user.LoginName, "role": role}, status)
	}
	setMember(owner, manager, domain.ProjectRoleSpaceAdmin, 200)
	setMember(manager, designer, domain.ProjectRoleMaintainer, 200)
	setMember(manager, designer, domain.ProjectRoleSpaceAdmin, 403)
	setMember(manager, manager, domain.ProjectRoleMember, 403)
	setMember(platform, designer, domain.ProjectRoleMember, 200)
	setMember(owner, assignee, domain.ProjectRoleMember, 200)
	setMember(owner, replacement, domain.ProjectRoleMember, 200)
	requestJSONAuthed[[]domain.BusinessFlow](t, h, platform, "GET", workAPI+query, nil, 200)
	requestJSONAuthed[[]map[string]any](t, h, platform, "GET", workAPI+space+"/members", nil, 200)
	call(designer, "GET", space+"/members", nil, 403)

	flow := domain.BusinessFlow{ProjectID: project, Name: "测试审批",
		Nodes: []domain.BusinessNode{{ID: "review", Name: "复核", Type: "approval", Assignee: assignee.ID}}}
	flow = requestJSONAuthed[domain.BusinessFlow](t, h, designer, "POST", workAPI+"/flows", flow, 200)
	flowBody := map[string]any{"input": map[string]any{}}
	call(replacement, "POST", "/flows/"+flow.ID+"/test", flowBody, 403)
	adminsURL := "/flows/" + flow.ID + "/admins"
	adminIDs := map[string][]int64{"adminIds": {replacement.ID}, "expectedAdminIds": {}}
	call(designer, "PUT", adminsURL, adminIDs, 204)
	call(replacement, "PUT", adminsURL, adminIDs, 409)
	call(replacement, "GET", adminsURL, nil, 200)
	call(replacement, "PUT", adminsURL, map[string][]int64{"adminIds": {}, "expectedAdminIds": {replacement.ID}}, 204)
	call(replacement, "GET", adminsURL, nil, 403)
	call(designer, "PUT", adminsURL, adminIDs, 204)
	call(owner, "DELETE", space+"/members/"+strconv.FormatInt(replacement.ID, 10), nil, 204)
	setMember(owner, replacement, domain.ProjectRoleMember, 200)
	call(replacement, "GET", adminsURL, nil, 403)
	call(platform, "GET", adminsURL, nil, 200)
	release := requestJSONAuthed[domain.BusinessRelease](t, h, designer, "POST", workAPI+"/flows/"+flow.ID+"/publish", map[string]int{"revision": flow.Revision}, 200)
	call(manager, "POST", "/flows/"+flow.ID+"/owner", map[string]int64{"userId": owner.ID}, 204)
	flow.Name = "已移交流程的旧草稿"
	call(designer, "POST", "/flows", flow, 404)
	call(designer, "POST", "/flows/"+flow.ID+"/test", flowBody, 403)
	if saved, err := store.BusinessFlow(flow.ID); err != nil || saved.CreatedBy != designer.ID || saved.OwnerID != owner.ID || saved.Revision != flow.Revision {
		t.Fatalf("flow transfer modified creation history or revision: %+v %v", saved, err)
	}
	call(owner, "POST", space+"/schedules", map[string]any{
		"name": "冻结验收", "releaseId": release.ID, "cron": "0 9 * * *", "timeZone": "Asia/Shanghai",
	}, 201)
	call(owner, "POST", space+"/webhooks", map[string]any{"name": "有效的业务接入", "releaseId": release.ID}, 201)
	call(platform, "POST", space+"/state/freeze", nil, 204)
	dueAt := time.Now().Add(48 * time.Hour)
	if due, err := store.DueBusinessSchedules(dueAt); err != nil || len(due) != 0 {
		t.Fatalf("frozen workspace has due schedules: %v %v", due, err)
	}
	call(owner, "POST", "/flows/"+flow.ID+"/test", flowBody, 409)
	setMember(owner, assignee, domain.ProjectRoleViewer, 409)
	call(manager, "POST", space+"/state/unfreeze", nil, 204)
	if due, err := store.DueBusinessSchedules(dueAt); err != nil || len(due) != 1 {
		t.Fatalf("unfrozen workspace must retain its original schedule: %v %v", due, err)
	}

	run, err := store.ReserveBusinessRun(domain.BusinessRun{ID: "govern-test-run", ProjectID: project, ReleaseID: release.ID, OwnerID: owner.ID,
		RequestKey: "governance-key", RequestHash: "governance-request", Attempt: 1}, release.Definition, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutRun(domain.Run{ID: run.EngineID(), WorkflowID: release.ID, Status: "waiting",
		Nodes: map[string]*domain.NodeRun{"review": {NodeID: "review", Status: "waiting_approval", Attempt: 1}}}); err != nil {
		t.Fatal(err)
	}
	runURL := "/runs/" + run.ID
	call(manager, "GET", runURL, nil, 200)
	call(platform, "GET", runURL, nil, 200)
	call(assignee, "GET", runURL, nil, 200)
	requestJSONAuthed[map[string]any](t, h, platform, "GET", "/api/runs/"+run.EngineID(), nil, 403)
	call(replacement, "GET", runURL, nil, 404)
	waiting := requestJSONAuthed[[]map[string]any](t, h, manager, "GET", workAPI+space+"/approvals", nil, 200)
	if len(waiting) != 1 || waiting[0]["assignee"] != assignee.LoginName {
		t.Fatalf("unexpected approval handoff list: %+v", waiting)
	}
	platformDependencyPath := workAPI + "/platform/users/" + strconv.FormatInt(owner.ID, 10) + "/dependencies"
	ownerDependencies := requestJSONAuthed[userDependencies](t, h, platform, "GET", platformDependencyPath, nil, 200)
	if len(ownerDependencies.Spaces) != 1 || len(ownerDependencies.Flows) != 1 || len(ownerDependencies.Triggers) != 2 {
		t.Fatalf("missing space, flow or trigger handoff: %+v", ownerDependencies)
	}
	memberDependencyPath := space + "/members/" + strconv.FormatInt(assignee.ID, 10) + "/dependencies"
	approverDependencies := requestJSONAuthed[userDependencies](t, h, manager, "GET", workAPI+memberDependencyPath, nil, 200)
	if len(approverDependencies.Approvals) != 1 {
		t.Fatalf("missing pending approval handoff: %+v", approverDependencies)
	}
	call(assignee, "GET", memberDependencyPath, nil, 403)
	call(manager, "GET", space+"/members/"+strconv.FormatInt(platform.ID, 10)+"/dependencies", nil, 404)
	assign := map[string]any{"nodeId": "review", "attempt": 1, "nodeAttempt": 1, "assigneeId": assignee.ID, "userId": replacement.ID, "reason": "测试交接"}
	invalidAssignee := map[string]any{"nodeId": "review", "attempt": 1, "nodeAttempt": 1, "assigneeId": assignee.ID, "userId": owner.ID, "reason": "不允许转回经办人"}
	call(platform, "POST", runURL+"/assignment", invalidAssignee, 400)
	call(platform, "POST", runURL+"/assignment", assign, 204)
	call(manager, "POST", runURL+"/assignment", assign, 409)
	call(assignee, "GET", runURL, nil, 404)
	if detail := call(replacement, "GET", runURL, nil, 200); detail["canReview"] != true {
		t.Fatalf("replacement cannot approve: %+v", detail)
	}
	runList := requestJSONAuthed[[]map[string]any](t, h, replacement, "GET", workAPI+"/runs?projectId="+project+"&flowId="+flow.ID, nil, 200)
	if len(runList) != 1 || runList[0]["id"] != run.ID {
		t.Fatalf("unexpected scoped runs: %v", runList)
	}
	older := requestJSONAuthed[[]map[string]any](t, h, replacement, "GET", workAPI+"/runs?projectId="+project+"&flowId="+flow.ID+"&before="+run.ID, nil, 200)
	if len(older) != 0 {
		t.Fatalf("unexpected earlier runs: %v", older)
	}
	call(assignee, "GET", "/runs?projectId="+project+"&before="+run.ID, nil, 404)
	requestJSONAuthed[[]domain.BusinessAuditEvent](t, h, platform, "GET", workAPI+"/platform/audit", nil, 200)
	call(owner, "DELETE", space+"/members/"+strconv.FormatInt(assignee.ID, 10), map[string]any{}, 204)
	call(assignee, "GET", space+"/members", nil, 403)
	call(platform, "POST", space+"/state/archive", nil, 204)
	call(owner, "GET", query, nil, 403)
	call(owner, "GET", runURL, nil, 200)
	call(platform, "POST", space+"/state/restore", nil, 204)
	call(owner, "GET", runURL, nil, 200)
	call(owner, "POST", space+"/owner", map[string]string{"login": manager.LoginName}, 204)
	if space, found := store.Project(project); !found || space.OwnerID != manager.ID ||
		domain.ProjectMemberRole(space, owner.ID) != domain.ProjectRoleSpaceAdmin {
		t.Fatalf("workspace transfer did not update owner and predecessor: %+v", space)
	}
	audit := requestJSONAuthed[[]domain.BusinessAuditEvent](t, h, owner, "GET", workAPI+space+"/audit", nil, 200)
	seen := map[string]bool{}
	for _, item := range audit {
		seen[item.Action] = true
	}
	for _, action := range []string{"space.create", "space.member", "flow.owner", "flow.admins", "space.freeze", "space.unfreeze", "task.assignment", "space.archive", "space.restore", "space.owner"} {
		if !seen[action] {
			t.Fatalf("no audit entry for %s", action)
		}
	}
}

func TestWorkCredentialChangeRevokesAccess(t *testing.T) {
	t.Setenv("LUMAFLOW_ENABLED", "1")
	t.Setenv("LUMAFLOW_SUPER_ADMIN", "govern-credential-super")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "workbench-regression-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	admin, err := store.CreateLocalAccount("govern-credential-admin", "fixture-credential", true)
	if err != nil {
		t.Fatal(err)
	}
	user, err := store.CreateLocalAccount("govern-credential-user", "fixture-credential", false)
	if err != nil {
		t.Fatal(err)
	}
	super, err := store.CreateLocalAccount("govern-credential-super", "fixture-credential", false)
	if err != nil {
		t.Fatal(err)
	}
	h := New(store, engine.New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	roleURL := workAPI + "/platform/users/" + strconv.FormatInt(user.ID, 10) + "/role"
	requestJSONAuthed[map[string]any](t, h, admin, "POST", roleURL, map[string]string{"role": "admin"}, 403)
	workNoContent(t, h, super, "POST", roleURL, map[string]string{"role": "admin"})
	requestJSONAuthed[[]map[string]any](t, h, user, "GET", workAPI+"/platform/users", nil, 200)
	workNoContent(t, h, super, "POST", roleURL, map[string]string{"role": "user"})
	requestJSONAuthed[map[string]any](t, h, user, "GET", workAPI+"/platform/users", nil, 403)
	protected := workAPI + "/platform/users/" + strconv.FormatInt(super.ID, 10)
	requestJSONAuthed[map[string]any](t, h, admin, "POST", protected+"/password", map[string]string{"newPassword": "fixture-changed"}, 403)
	workNoContent(t, h, admin, "POST", workAPI+"/platform/users/"+strconv.FormatInt(user.ID, 10)+"/profile",
		map[string]string{"displayName": "统一资料"})
	put := func(body map[string]any, status int) {
		requestJSONAuthed[map[string]any](t, h, user, http.MethodPut, workAPI+"/profile", body, status)
	}
	put(map[string]any{"displayName": "材料复核员", "email": "reviewer@example.test", "disabled": true, "platformAdmin": true}, 200)
	put(map[string]any{"displayName": "无效头像", "avatar": "data:image/svg+xml;base64,PHN2Zy8+"}, 400)
	me := requestJSONAuthed[map[string]any](t, h, user, "GET", workAPI+"/session", nil, 200)
	if me["displayName"] != "材料复核员" || me["email"] != "reviewer@example.test" || me["disabled"] != false || me["platformAdmin"] != false || me["hasPassword"] != true {
		t.Fatalf("unexpected profile: %+v", me)
	}
	requestJSONAuthed[map[string]any](t, h, user, "POST", workAPI+"/profile/password", map[string]any{"currentPassword": "fixture-wrong", "newPassword": "fixture-new-credential", "confirmPassword": "fixture-new-credential"}, 400)
	workNoContent(t, h, user, "POST", workAPI+"/profile/password", map[string]any{"currentPassword": "fixture-credential", "newPassword": "fixture-new-credential", "confirmPassword": "fixture-new-credential"})
	if store.CheckLocalPassword(user.ID, "fixture-credential") || !store.CheckLocalPassword(user.ID, "fixture-new-credential") {
		t.Fatal("password was not replaced")
	}
	statusURL := workAPI + "/platform/users/" + strconv.FormatInt(user.ID, 10) + "/status"
	workNoContent(t, h, admin, "POST", statusURL, map[string]any{"disabled": true})
	requestJSONAuthed[map[string]any](t, h, user, "GET", workAPI+"/session", nil, 401)
	workNoContent(t, h, admin, "POST", statusURL, map[string]any{"disabled": false})
	if !store.BusinessAccountEnabled(user.ID) {
		t.Fatal("account did not reactivate")
	}
}

func TestWorkOpenSpaceAndScopedResources(t *testing.T) {
	t.Setenv("LUMAFLOW_ENABLED", "1")
	t.Setenv("LUMAFLOW_ALLOW_MEMBER_SPACE_CREATION", "0")
	t.Setenv("LUMAFLOW_DELEGATED_CONNECTION_HOSTS", "approved.example.test")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "workbench-regression-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	for _, user := range []domain.User{
		{LoginName: "work-join-admin", PlatformRole: domain.PlatformRoleAdmin},
		{LoginName: "work-join-member"},
	} {
		if err := store.PutUser(user); err != nil {
			t.Fatal(err)
		}
	}
	admin, _ := store.UserByLoginName("work-join-admin")
	member, _ := store.UserByLoginName("work-join-member")
	h := New(store, engine.New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	call := func(actor domain.User, method, path string, payload any, status int) map[string]any {
		t.Helper()
		return requestJSONAuthed[map[string]any](t, h, actor, method, workAPI+path, payload, status)
	}
	project := call(admin, "POST", "/spaces", map[string]string{"name": "原名称"}, 201)["id"].(string)
	space := "/spaces/" + project
	joinable := func() []map[string]any {
		return requestJSONAuthed[[]map[string]any](t, h, member, "GET", workAPI+"/spaces/joinable", nil, 200)
	}
	if items := joinable(); len(items) != 0 {
		t.Fatalf("closed space is discoverable: %+v", items)
	}
	call(member, "POST", space+"/join", nil, 403)
	call(admin, "PUT", space+"/settings", map[string]any{"name": "", "joinOpen": true}, 400)
	workNoContent(t, h, admin, "PUT", workAPI+space+"/settings", map[string]any{"name": "可加入空间", "joinOpen": true})
	if items := joinable(); len(items) != 1 || items[0]["id"] != project || items[0]["name"] != "可加入空间" {
		t.Fatalf("wrong joinable space: %+v", items)
	}
	workNoContent(t, h, member, "POST", workAPI+space+"/join", nil)
	workNoContent(t, h, member, "POST", workAPI+space+"/join", nil)
	if items := joinable(); len(items) != 0 {
		t.Fatalf("joined space is still joinable: %+v", items)
	}
	roster := requestJSONAuthed[[]map[string]any](t, h, admin, "GET", workAPI+space+"/members", nil, 200)
	if len(roster) != 2 || roster[1]["id"] != float64(member.ID) || roster[1]["role"] != domain.ProjectRoleMember {
		t.Fatalf("joining did not create exactly one ordinary membership: %+v", roster)
	}
	call(member, "GET", space+"/members", nil, 403)

	newFlow := func(name string) domain.BusinessFlow {
		t.Helper()
		return requestJSONAuthed[domain.BusinessFlow](t, h, member, "POST", workAPI+"/flows", domain.BusinessFlow{
			ProjectID: project, Name: name,
			Nodes: []domain.BusinessNode{{ID: "summary", Name: "汇总", Type: "script", Config: "summary"}},
		}, 200)
	}
	flow, separate := newFlow("专用资源"), newFlow("另一个流程")
	scope, other := "?flowId="+flow.ID, "?flowId="+separate.ID
	resources, connections := space+"/resources", space+"/resources/connections"
	conn := map[string]string{"name": "流程 API", "endpoint": "https://approved.example.test/data", "kind": "api"}
	call(member, "POST", connections, conn, 403)
	conn["secretEnv"] = "LUMAFLOW_SECRET_EXAMPLE"
	call(member, "POST", connections+scope, conn, 403)
	delete(conn, "secretEnv")
	conn["id"] = call(member, "POST", connections+scope, conn, 200)["id"].(string)
	conn["name"] = "已更新的流程 API"
	call(member, "POST", connections+scope, conn, 200)
	call(member, "POST", connections+other, conn, 404)

	details := call(member, "GET", resources+scope, nil, 200)
	if details["canManageConnections"] != true {
		t.Fatalf("flow owner cannot manage delegated resources: %+v", details)
	}
	list := details["connections"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["name"] != conn["name"] || list[0].(map[string]any)["editable"] != true {
		t.Fatalf("scoped connection is missing: %+v", list)
	}
	for _, query := range []string{"", other} {
		if unrelated := call(member, "GET", resources+query, nil, 200)["connections"].([]any); len(unrelated) != 0 {
			t.Fatalf("private connection is visible outside its flow: %+v", unrelated)
		}
	}

	// A manually submitted resource ID still cannot cross the runtime scope.
	separate.Nodes = []domain.BusinessNode{{ID: "request", Name: "请求", Type: "api", Config: conn["id"]}}
	separate = requestJSONAuthed[domain.BusinessFlow](t, h, member, "POST", workAPI+"/flows", separate, 200)
	call(member, "POST", "/flows/"+separate.ID+"/publish", map[string]int{"revision": separate.Revision}, 400)
	resource := map[string]string{"type": "connection", "id": conn["id"], "action": "void"}
	call(member, "POST", resources+"/lifecycle"+other, resource, 404)
	call(member, "POST", resources+"/lifecycle"+scope, resource, 200)
	resource["action"] = "delete"
	call(member, "POST", resources+"/lifecycle"+scope, resource, 409)
	workNoContent(t, h, admin, "POST", workAPI+space+"/state/archive", nil)
	call(member, "POST", space+"/join", nil, 403)
}

func TestWorkPlatformMemberProvisioning(t *testing.T) {
	t.Setenv("LUMAFLOW_ENABLED", "1")
	t.Setenv("LUMAFLOW_SUPER_ADMIN", "platform-fixture-super")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "workbench-regression-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	platform, err := store.CreateLocalAccount("platform-fixture-admin", "fixture-credential", true)
	if err != nil {
		t.Fatal(err)
	}
	h := New(store, engine.New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	const users = workAPI + "/platform/users"
	provision := map[string]string{"login": "platform-fixture-user", "password": "fixture-credential", "confirmPassword": "fixture-credential"}
	requestJSONAuthed[map[string]any](t, h, platform, "POST", users,
		map[string]string{"login": "platform-fixture-super", "password": "fixture-credential", "confirmPassword": "fixture-credential"}, 400)
	requestJSONAuthed[map[string]any](t, h, platform, "POST", users,
		map[string]string{"login": provision["login"], "password": provision["password"], "confirmPassword": "fixture-mismatch"}, 400)
	created := requestJSONAuthed[map[string]any](t, h, platform, "POST", users, provision, 201)
	if created["name"] != provision["login"] || created["disabled"] != false {
		t.Fatalf("incorrect new account: %+v", created)
	}
	requestJSONAuthed[map[string]any](t, h, platform, "POST", users, provision, 409)
	member, _ := store.UserByLoginName(provision["login"])
	requestJSONAuthed[map[string]any](t, h, member, "POST", users, provision, 403)
	path := users + "/" + strconv.FormatInt(member.ID, 10)
	requestJSONAuthed[map[string]any](t, h, platform, "POST", path+"/password",
		map[string]string{"newPassword": "fixture-reset-password", "confirmPassword": "fixture-mismatch"}, 400)
	if !store.CheckLocalPassword(member.ID, provision["password"]) {
		t.Fatal("mismatch changed the account password")
	}
	workNoContent(t, h, platform, "POST", path+"/password", map[string]string{"newPassword": "fixture-reset-password", "confirmPassword": "fixture-reset-password"})
	if store.CheckLocalPassword(member.ID, provision["password"]) || !store.CheckLocalPassword(member.ID, "fixture-reset-password") {
		t.Fatal("administrator reset did not replace the local credential")
	}
}
