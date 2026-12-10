package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

type workQueryFixture struct {
	store                          *repo.Store
	handler                        http.Handler
	project, other, oldRun, flow   string
	admin, reviewer, viewer, spare domain.User
}

func seedWorkQueries(t *testing.T) workQueryFixture {
	t.Helper()
	t.Setenv("LUMAFLOW_ENABLED", "1")
	t.Setenv("LUMAFLOW_SUPER_ADMIN", "polish-admin")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "isolated-test-session-signing-value")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	t.Setenv("AGENTFLOW_ASSISTANT_SESSION_DIR", filepath.Join(t.TempDir(), "assistant"))
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	create := func(account string, admin bool) domain.User {
		t.Helper()
		role := ""
		if admin {
			role = "admin"
		}
		if err := store.PutUser(domain.User{LoginName: account, PlatformRole: role}); err != nil {
			t.Fatal(err)
		}
		user, _ := store.UserByLoginName(account)
		return user
	}
	f := workQueryFixture{store: store, admin: create("polish-admin", true), reviewer: create("polish-reviewer", false),
		viewer: create("polish-viewer", false), spare: create("polish-candidate", false)}
	f.handler = New(store, engine.New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	call := func(method, endpoint string, data any, status int) map[string]any {
		t.Helper()
		return requestJSONAuthed[map[string]any](t, f.handler, f.admin, method, workAPI+endpoint, data, status)
	}
	f.project = call("POST", "/spaces", map[string]string{"name": "月结验收空间"}, 201)["id"].(string)
	f.other = call("POST", "/spaces", map[string]string{"name": "独立验收空间"}, 201)["id"].(string)
	space := "/spaces/" + f.project
	call("PUT", space+"/member", map[string]string{"login": f.reviewer.LoginName, "role": "member"}, 200)
	call("PUT", space+"/member", map[string]string{"login": f.viewer.LoginName, "role": "viewer"}, 200)
	if err := store.SaveBusinessProfile(domain.BusinessUserProfile{UserID: f.admin.ID, DisplayName: "验收负责人"}, f.admin.ID); err != nil {
		t.Fatal(err)
	}
	publish := func(name string, assignee int64) domain.BusinessRelease {
		t.Helper()
		flow := requestJSONAuthed[domain.BusinessFlow](t, f.handler, f.admin, "POST", workAPI+"/flows", domain.BusinessFlow{
			ProjectID: f.project, Name: name,
			Fields: []domain.BusinessField{{Key: "period", Label: "账期", Type: "date", Required: true}},
			Nodes:  []domain.BusinessNode{{ID: "review", Name: "财务复核", Type: "approval", Assignee: assignee}},
		}, 200)
		return requestJSONAuthed[domain.BusinessRelease](t, f.handler, f.admin, "POST", workAPI+"/flows/"+flow.ID+"/publish",
			map[string]int{"revision": flow.Revision}, 200)
	}
	old := publish("历史账期复核", f.reviewer.ID)
	recent := publish("日常事项", f.reviewer.ID)
	f.flow = old.FlowID
	call("POST", space+"/schedules", map[string]any{"name": "月末执行", "releaseId": recent.ID, "cron": "0 9 * * *",
		"timeZone": "Asia/Shanghai", "input": map[string]string{"period": "2026-11-30"}}, 201)
	hook := call("POST", space+"/webhooks", map[string]any{"name": "余额同步", "releaseId": recent.ID}, 201)
	app := call("POST", "/apps", domain.BusinessApp{ProjectID: f.project, Name: "月结工作台", Flows: []string{old.FlowID, recent.FlowID}, Columns: []string{"app", "updatedAt"}}, 200)
	created := time.Now().UTC().Add(-48 * time.Hour)
	f.oldRun = "polish-old-run"
	runs := []domain.BusinessRun{{ID: f.oldRun, ProjectID: f.project, AppID: app["id"].(string), ReleaseID: old.ID,
		OwnerID: f.admin.ID, Attempt: 1, RequestKey: f.oldRun, CreatedAt: created}}
	for i := range 205 {
		id := fmt.Sprintf("polish-run-%03d", i)
		run := domain.BusinessRun{ID: id, ProjectID: f.project, AppID: app["id"].(string), ReleaseID: recent.ID,
			OwnerID: f.admin.ID, Attempt: 1, RequestKey: id, CreatedAt: created.Add(time.Duration(i+1) * time.Minute)}
		if i == 204 {
			run.AppID, run.WebhookID = "", hook["id"].(string)
		}
		runs = append(runs, run)
	}
	if err := store.DB.Create(&runs).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.PutRun(domain.Run{ID: runs[0].EngineID(), WorkflowID: old.ID, Status: "waiting",
		Nodes: map[string]*domain.NodeRun{"review": {NodeID: "review", Status: "waiting_approval", Attempt: 1, StartedAt: created}}}); err != nil {
		t.Fatal(err)
	}
	for i := range 23 {
		event := domain.BusinessAuditEvent{ProjectID: f.project, ActorID: f.admin.ID, Action: "space.member",
			Target: fmt.Sprintf("review_batch_%02d", i), Detail: "合成审批成员调整", CreatedAt: created}
		if err := store.RecordBusinessAudit(event); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.RecordBusinessAudit(domain.BusinessAuditEvent{ProjectID: f.other, ActorID: f.admin.ID, Action: "space.member",
		Target: "review_batch_other", CreatedAt: created}); err != nil {
		t.Fatal(err)
	}
	notices := make([]domain.BusinessNotification, 0, 53)
	for i := range 53 {
		owner := f.admin.ID
		if i == 52 {
			owner = f.reviewer.ID
		}
		notices = append(notices, domain.BusinessNotification{ProjectID: f.project, OwnerID: owner, RunID: f.oldRun,
			EventKey: fmt.Sprintf("work-polish-notice-%d", i), Name: old.Definition.Name, Status: "succeeded", CreatedAt: created})
	}
	if err := store.DB.Create(&notices).Error; err != nil {
		t.Fatal(err)
	}
	return f
}

func TestWorkQueryPaginationAndInbox(t *testing.T) {
	f := seedWorkQueries(t)
	type page struct {
		Items  []map[string]any
		Next   string
		Unread int
	}
	get := func(user domain.User, endpoint string, status int) page {
		t.Helper()
		return requestJSONAuthed[page](t, f.handler, user, "GET", workAPI+endpoint, nil, status)
	}
	space := "/spaces/" + f.project
	query := "/runs?projectId=" + f.project
	legacy := requestJSONAuthed[[]map[string]any](t, f.handler, f.reviewer, "GET", workAPI+query, nil, 200)
	if len(legacy) != 200 || legacy[len(legacy)-1]["id"] == f.oldRun {
		t.Fatalf("expected the old task beyond the latest 200: %d rows", len(legacy))
	}
	first := get(f.reviewer, query+"&pageSize=1&status=waiting&q="+url.QueryEscape("历史账期"), 200)
	if len(first.Items) != 1 || first.Items[0]["id"] != f.oldRun || first.Next != "" {
		t.Fatalf("history lookup: %+v", first)
	}
	hook := get(f.reviewer, query+"&pageSize=1&source=webhook", 200)
	if len(hook.Items) != 1 || hook.Items[0]["source"] != "webhook" {
		t.Fatalf("webhook source: %+v", hook)
	}
	a := get(f.reviewer, query+"&pageSize=1", 200)
	b := get(f.reviewer, query+"&pageSize=1&before="+a.Next, 200)
	if len(a.Items) != 1 || len(b.Items) != 1 || a.Items[0]["id"] == b.Items[0]["id"] {
		t.Fatalf("task page cursor: %+v, %+v", a, b)
	}
	if got := get(f.viewer, query+"&pageSize=1&q="+f.oldRun, 200); len(got.Items) != 0 {
		t.Fatalf("viewer saw private task: %+v", got)
	}
	inbox := requestJSONAuthed[[]map[string]any](t, f.handler, f.reviewer, "GET", workAPI+space+"/inbox", nil, 200)
	if len(inbox) != 1 || inbox[0]["id"] != f.oldRun || inbox[0]["pendingSince"] == nil || inbox[0]["originator"] == nil {
		t.Fatalf("old pending approval missing: %+v", inbox)
	}
	search := "/runs?scope=all&pageSize=1&todo=true&flowName=" + url.QueryEscape("账期") +
		"&originator=" + url.QueryEscape("验收负责人") + "&handler=polish-reviewer"
	if pending := get(f.admin, search, 200); len(pending.Items) != 1 ||
		pending.Items[0]["id"] != f.oldRun || pending.Items[0]["projectId"] != f.project ||
		pending.Items[0]["canReview"] != false || pending.Items[0]["currentHandlers"] == nil {
		t.Fatalf("visible pending tasks: %+v", pending)
	}
	if assigned := get(f.reviewer, search+"&assigned=true", 200); len(assigned.Items) != 1 || assigned.Items[0]["canReview"] != true {
		t.Fatalf("assigned pending tasks: %+v", assigned)
	}
	for i := range 31 {
		run, err := f.store.BusinessRun(fmt.Sprintf("polish-run-%03d", i))
		if err != nil {
			t.Fatal(err)
		}
		if err := f.store.PutRun(domain.Run{ID: run.EngineID(), WorkflowID: run.ReleaseID, Status: "waiting",
			Nodes: map[string]*domain.NodeRun{"review": {NodeID: "review", Status: "waiting_approval", Attempt: 1, StartedAt: run.CreatedAt}}}); err != nil {
			t.Fatal(err)
		}
	}
	pendingQuery := query + "&assigned=true&pageSize=30"
	firstInbox := get(f.reviewer, pendingQuery, 200)
	if len(firstInbox.Items) != 30 || firstInbox.Next == "" {
		t.Fatalf("expected 30 pending approvals and a cursor, got %d", len(firstInbox.Items))
	}
	lastInbox := get(f.reviewer, pendingQuery+"&before="+url.QueryEscape(firstInbox.Next), 200)
	if len(lastInbox.Items) != 2 || lastInbox.Next != "" {
		t.Fatalf("expected two pending approvals on the last page, got %d", len(lastInbox.Items))
	}
	seen := map[any]bool{}
	for _, item := range append(firstInbox.Items, lastInbox.Items...) {
		if seen[item["id"]] || item["canReview"] != true {
			t.Fatalf("duplicate or unassigned approval: %+v", item)
		}
		seen[item["id"]] = true
	}
	for _, user := range []domain.User{f.viewer, f.spare} {
		if invisible := get(user, search, 200); len(invisible.Items) != 0 {
			t.Fatalf("query returned a hidden task for %s: %+v", user.LoginName, invisible)
		}
	}
	recent := requestJSONAuthed[[]string](t, f.handler, f.admin, "GET", workAPI+space+"/recent-flows", nil, 200)
	if len(recent) != 2 || recent[1] != f.flow {
		t.Fatalf("unexpected recent distinct workflows: %v", recent)
	}
	filter := "?pageSize=20&action=space.member&target=review_batch_&actor=" + url.QueryEscape("验收负责人")
	a = get(f.admin, space+"/audit"+filter+"&spaceId="+f.other, 200)
	b = get(f.admin, space+"/audit"+filter+"&before="+a.Next, 200)
	if len(a.Items) != 20 || len(b.Items) != 3 || b.Next != "" || b.Items[0]["projectId"] != f.project {
		t.Fatalf("audit filters and cursor: %d, %d, next %q", len(a.Items), len(b.Items), b.Next)
	}
	other := get(f.admin, "/platform/audit"+filter+"&spaceId="+f.other, 200)
	if len(other.Items) != 1 || other.Items[0]["projectId"] != f.other {
		t.Fatalf("platform space filter: %+v", other)
	}
	get(f.reviewer, space+"/audit?pageSize=20", 403)
	get(f.admin, space+"/audit?pageSize=101", 400)
	get(f.admin, query+"&pageSize=20&from=invalid", 400)

	base := space + "/notifications"
	older := get(f.admin, base+"?pageSize=50&unread=true", 200)
	last := get(f.admin, base+"?pageSize=50&unread=true&before="+older.Next, 200)
	if older.Unread != 52 || len(older.Items) != 50 || last.Unread != 52 || len(last.Items) != 2 || last.Next != "" {
		t.Fatalf("notification count and history: %d, %d/%d", older.Unread, len(older.Items), len(last.Items))
	}
	workNoContent(t, f.handler, f.admin, "POST", workAPI+base+"/read-all", nil)
	if mine, member := get(f.admin, base+"?pageSize=1&unread=true", 200), get(f.reviewer, base+"?pageSize=1&unread=true", 200); mine.Unread != 0 || member.Unread != 1 {
		t.Fatalf("read-all must be scoped to the current account: %+v %+v", mine, member)
	}
	candidates := requestJSONAuthed[[]workPerson](t, f.handler, f.admin, "GET", workAPI+space+"/member-candidates?q=candidate", nil, 200)
	if len(candidates) != 1 || candidates[0].Account != f.spare.LoginName {
		t.Fatalf("member search: %+v", candidates)
	}
	workNoContent(t, f.handler, f.admin, "POST", workAPI+space+"/state/freeze", nil)
	inbox = requestJSONAuthed[[]map[string]any](t, f.handler, f.reviewer, "GET", workAPI+space+"/inbox", nil, 200)
	if len(inbox) != 0 {
		t.Fatalf("frozen workspace exposed inbox actions: %+v", inbox)
	}
	if assigned := get(f.reviewer, search+"&assigned=true", 200); len(assigned.Items) != 0 {
		t.Fatalf("frozen workspace exposed actionable tasks: %+v", assigned)
	}
}

func TestBusinessWorkbenchScopesAdditionalFieldsToPublishedFlows(t *testing.T) {
	f := seedWorkQueries(t)
	column := "field:" + f.flow + ":period"
	app := requestJSONAuthed[domain.BusinessApp](t, f.handler, f.admin, "POST", workAPI+"/apps", domain.BusinessApp{
		ProjectID: f.project, Name: "带账期列", Flows: []string{f.flow}, Columns: []string{column, "field:unknown:period", "field:period"},
	}, 200)
	if len(app.Columns) != 2 || app.Columns[0] != column || app.Columns[1] != "field:period" {
		t.Fatalf("scoped and legacy columns were not preserved: %v", app.Columns)
	}
	type fieldColumn struct{ Key, Label, Type string }
	type workbench struct {
		ID           string
		ColumnFields map[string][]fieldColumn
	}
	list := requestJSONAuthed[[]workbench](t, f.handler, f.reviewer, "GET", workAPI+"/apps?projectId="+f.project, nil, 200)
	for _, item := range list {
		if item.ID != app.ID {
			continue
		}
		if fields := item.ColumnFields[f.flow]; len(fields) != 1 || fields[0] != (fieldColumn{"period", "账期", "date"}) {
			t.Fatalf("expected stable published metadata, got %+v", fields)
		}
		return
	}
	t.Fatal("configured workbench not visible")
}

func TestBusinessAuditFindsRenamedOrDeletedConfigByDisplayName(t *testing.T) {
	f := seedWorkQueries(t)
	now := time.Now().UTC()
	channel := domain.BusinessNotificationChannel{ID: "audit-channel", Name: "审计测试渠道", Kind: "wecom_group",
		Spaces: []string{f.project}, Disabled: true, DeletedAt: &now, Credential: "test-sentinel"}
	if err := f.store.DB.Create(&channel).Error; err != nil {
		t.Fatal(err)
	}
	action := "notification.channel.delete"
	if err := f.store.RecordBusinessAudit(domain.BusinessAuditEvent{ActorID: f.admin.ID, Action: action, Target: channel.ID}); err != nil {
		t.Fatal(err)
	}
	query := url.Values{"pageSize": {"20"}, "action": {action}, "target": {channel.Name}}
	page := requestJSONAuthed[struct{ Items []domain.BusinessAuditEvent }](t, f.handler, f.admin, "GET", workAPI+"/platform/audit?"+query.Encode(), nil, 200)
	if len(page.Items) != 1 || page.Items[0].TargetName != channel.Name || page.Items[0].Action != action || page.Items[0].Target != channel.ID {
		t.Fatalf("audit record lost its name, code or raw ID: %v", page.Items)
	}
	if err := f.store.RecordBusinessAudit(domain.BusinessAuditEvent{ActorID: f.admin.ID, Action: "monitor.rule.save", Detail: "idle"}); err != nil {
		t.Fatal(err)
	}
	query.Set("target", "流程闲置")
	query.Set("action", "monitor.rule.save")
	rules := requestJSONAuthed[struct{ Items []domain.BusinessAuditEvent }](t, f.handler, f.admin, "GET", workAPI+"/platform/audit?"+query.Encode(), nil, 200)
	if len(rules.Items) != 1 || rules.Items[0].TargetName != "流程闲置" || rules.Items[0].Detail != "idle" {
		t.Fatalf("rule audit name or raw code missing: %v", rules.Items)
	}

}
