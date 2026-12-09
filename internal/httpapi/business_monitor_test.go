package httpapi

import (
	"fmt"
	"net/url"
	"slices"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestBusinessMonitorPermissionsAndRulePages(t *testing.T) {
	f := seedWorkQueries(t)
	space := workAPI + "/spaces/" + f.project
	platform := workAPI + "/platform/monitor"
	requestJSONAuthed[any](t, f.handler, f.admin, "PUT", space+"/member", map[string]string{
		"login": f.reviewer.LoginName, "role": "space_admin",
	}, 200)
	now := time.Now().UTC()
	for _, item := range []domain.BusinessMonitorAlert{
		{ID: "own-alert", ProjectID: f.project, Kind: domain.MonitorStalled, Status: "open", ObservedSince: now},
		{ID: "other-alert", ProjectID: f.other, Kind: domain.MonitorStalled, Status: "open", ObservedSince: now},
	} {
		if err := f.store.DB.Create(&item).Error; err != nil {
			t.Fatal(err)
		}
	}
	alerts := requestJSONAuthed[struct{ Items []domain.BusinessMonitorAlert }](t, f.handler, f.reviewer, "GET", space+"/monitor?spaceId="+f.other, nil, 200)
	if len(alerts.Items) != 1 || alerts.Items[0].ID != "own-alert" {
		t.Fatalf("scope leaked: %v", alerts.Items)
	}
	requestJSONAuthed[any](t, f.handler, f.reviewer, "GET", space+"/monitor/alerts/own-alert", nil, 200)
	requestJSONAuthed[any](t, f.handler, f.reviewer, "GET", space+"/monitor/alerts/other-alert", nil, 404)
	requestJSONAuthed[any](t, f.handler, f.reviewer, "GET", workAPI+"/spaces/"+f.other+"/monitor", nil, 403)
	requestJSONAuthed[any](t, f.handler, f.reviewer, "POST", space+"/monitor/alerts/own-alert", map[string]string{"action": "acknowledge"}, 403)
	requestJSONAuthed[any](t, f.handler, f.reviewer, "GET", space+"/monitor/rules", nil, 403)
	requestJSONAuthed[any](t, f.handler, f.reviewer, "GET", platform+"/rules", nil, 403)
	rule := domain.BusinessMonitorRule{Kind: domain.MonitorStalled, Enabled: true, Minutes: 42}
	requestJSONAuthed[any](t, f.handler, f.reviewer, "PUT", space+"/monitor/rules", rule, 403)
	requestJSONAuthed[any](t, f.handler, f.reviewer, "PUT", platform+"/rules", rule, 403)
	requestJSONAuthed[any](t, f.handler, f.admin, "PUT", platform+"/rules", rule, 200)
	assertWorkStatus(t, f.handler, f.admin, "POST", platform+"/alerts/own-alert", map[string]string{"action": "acknowledge"}, 204)

	for i := range 29 {
		override := domain.BusinessMonitorRule{SpaceID: fmt.Sprintf("scope-%03d", i), Kind: rule.Kind, Minutes: 60, Enabled: true}
		if err := f.store.CreateBusinessMonitorRule(override, domain.BusinessAuditEvent{ActorID: f.admin.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.store.SetUserPlatformRole(f.spare.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	flow := domain.BusinessMonitorRule{SpaceID: f.project, FlowID: f.flow, Kind: rule.Kind, Enabled: true, Minutes: 84}
	requestJSONAuthed[any](t, f.handler, f.spare, "POST", platform+"/rules", flow, 201)
	requestJSONAuthed[any](t, f.handler, f.spare, "POST", platform+"/rules", flow, 409)
	type rulePage struct {
		Items, Defaults []domain.BusinessMonitorRule
		Page            int
		HasNext         bool
	}
	first := requestJSONAuthed[rulePage](t, f.handler, f.spare, "GET", platform+"/rules?page=1", nil, 200)
	second := requestJSONAuthed[rulePage](t, f.handler, f.spare, "GET", platform+"/rules?page=2", nil, 200)
	if len(first.Items) != 30 || !first.HasNext || len(second.Items) != 4 || second.HasNext || second.Page != 2 ||
		first.Items[0] != rule || !slices.Contains(first.Items, flow) || slices.Contains(first.Items, second.Items[0]) {
		t.Fatalf("invalid pages: %v / %v", first, second)
	}

	toggle := map[string]any{"kind": rule.Kind, "enabled": false}
	requestJSONAuthed[any](t, f.handler, f.reviewer, "POST", platform+"/rules/status", toggle, 403)
	assertWorkStatus(t, f.handler, f.spare, "POST", platform+"/rules/status", toggle, 204)
	rule.Minutes = 87
	saved := requestJSONAuthed[domain.BusinessMonitorRule](t, f.handler, f.spare, "PUT", platform+"/rules", rule, 200)
	if saved.Enabled || saved.Minutes != rule.Minutes {
		t.Fatalf("threshold save overwrote status: %+v", saved)
	}
	toggle["enabled"] = true
	assertWorkStatus(t, f.handler, f.spare, "POST", platform+"/rules/status", toggle, 204)
	page := requestJSONAuthed[rulePage](t, f.handler, f.admin, "GET", platform+"/rules", nil, 200)
	if page.Items[0] != rule {
		t.Fatalf("status change overwrote threshold: %+v", page.Items[0])
	}
	toggle["spaceId"] = f.other
	requestJSONAuthed[any](t, f.handler, f.admin, "POST", platform+"/rules/status", toggle, 404)

}

func TestBusinessSuperAdminAccountEditsRequireSameActor(t *testing.T) {
	f := seedWorkQueries(t)
	if err := f.store.SetUserPlatformRole(f.spare.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	target := fmt.Sprintf("%s/platform/users/%d/", workAPI, f.admin.ID)
	for _, action := range []string{"profile", "password", "directory", "status", "role"} {
		assertWorkStatus(t, f.handler, f.spare, "POST", target+action, map[string]string{"workEmail": "other@example.test"}, 403)
	}
	assertWorkStatus(t, f.handler, f.admin, "POST", target+"directory", map[string]string{"workEmail": "self@example.test"}, 204)
	own := requestJSONAuthed[map[string]any](t, f.handler, f.admin, "GET", workAPI+"/profile", nil, 200)
	if own["workEmail"] != "self@example.test" {
		t.Fatalf("super administrator cannot read self-managed work contact: %v", own["workEmail"])
	}
	assertWorkStatus(t, f.handler, f.admin, "PUT", workAPI+"/profile", map[string]string{"displayName": "本人更新"}, 200)
}

func TestBusinessMonitorRuleDuplicateMoveAndSoftDelete(t *testing.T) {
	f := seedWorkQueries(t)
	base := workAPI + "/platform/monitor/rules"
	type check struct{ Duplicate bool }
	global := domain.BusinessMonitorRule{Kind: domain.MonitorStalled, Minutes: 37}
	if !requestJSONAuthed[check](t, f.handler, f.admin, "POST", base+"/check", global, 200).Duplicate {
		t.Fatal("missing built-in rule conflict")
	}
	assertWorkStatus(t, f.handler, f.admin, "POST", base, global, 409)
	assertWorkStatus(t, f.handler, f.admin, "DELETE", base, global, 409)
	assertWorkStatus(t, f.handler, f.admin, "POST", base+"/status", global, 204)
	assertWorkStatus(t, f.handler, f.admin, "DELETE", base, global, 204)
	current, err := f.store.BusinessMonitorRules("", true)
	if err != nil || slices.ContainsFunc(current, func(rule domain.BusinessMonitorRule) bool { return rule.Kind == global.Kind }) {
		t.Fatalf("deleted default still applies: %v %v", current, err)
	}
	if requestJSONAuthed[check](t, f.handler, f.admin, "POST", base+"/check", global, 200).Duplicate {
		t.Fatal("deleted default still conflicts")
	}
	fresh := requestJSONAuthed[domain.BusinessMonitorRule](t, f.handler, f.admin, "POST", base, global, 201)
	if !fresh.Enabled || fresh.Minutes != global.Minutes {
		t.Fatalf("recreated default: %+v", fresh)
	}

	scoped := domain.BusinessMonitorRule{SpaceID: f.project, FlowID: f.flow, Kind: global.Kind, Minutes: 57}
	requestJSONAuthed[any](t, f.handler, f.admin, "POST", base, scoped, 201)
	scoped.FlowID = ""
	if !requestJSONAuthed[check](t, f.handler, f.admin, "POST", base+"/check", scoped, 200).Duplicate {
		t.Fatal("same kind and space with a different flow must conflict")
	}
	assertWorkStatus(t, f.handler, f.admin, "POST", base, scoped, 409)
	scoped.FlowID = f.flow
	assertWorkStatus(t, f.handler, f.admin, "POST", base+"/status", scoped, 204)
	moved := requestJSONAuthed[domain.BusinessMonitorRule](t, f.handler, f.admin, "PUT", base, map[string]any{
		"spaceId": f.other, "kind": domain.MonitorApprovalApply, "minutes": 300, "previous": scoped,
	}, 200)
	if moved.Enabled || moved.SpaceID != f.other || moved.Kind != domain.MonitorApprovalApply || moved.Minutes != 300 {
		t.Fatalf("unexpected edited rule: %+v", moved)
	}
	assertWorkStatus(t, f.handler, f.admin, "POST", base+"/status", scoped, 404)
	assertWorkStatus(t, f.handler, f.admin, "DELETE", base, moved, 204)
}

func TestBusinessMonitorAlertFilteringAndActions(t *testing.T) {
	f := seedWorkQueries(t)
	base := workAPI + "/platform/monitor"
	now := time.Now().UTC().Truncate(time.Second)
	for i := range 52 {
		alert := domain.BusinessMonitorAlert{
			ID: fmt.Sprintf("candidate-%02d", i), ProjectID: f.project, FlowID: f.flow, FlowName: "月结 Check",
			Kind: domain.MonitorStalled, Status: "open", Severity: "high", OpenedAt: now, ObservedSince: now,
		}
		if err := f.store.DB.Create(&alert).Error; err != nil {
			t.Fatal(err)
		}
	}
	other := domain.BusinessMonitorAlert{ID: "foreign", ProjectID: f.other, FlowName: "月结 Check",
		Kind: domain.MonitorStalled, Status: "open", Severity: "high", OpenedAt: now}
	if err := f.store.DB.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	query := url.Values{
		"spaceId": {f.project}, "flowId": {f.flow}, "flowName": {"check"}, "kind": {domain.MonitorStalled}, "severity": {"high"},
		"from": {now.Add(-time.Hour).Format(time.RFC3339)}, "until": {now.Add(time.Hour).Format(time.RFC3339)},
	}
	type alertPage struct {
		Items []domain.BusinessMonitorAlert
		Next  string
	}
	first := requestJSONAuthed[alertPage](t, f.handler, f.admin, "GET", base+"?"+query.Encode(), nil, 200)
	if len(first.Items) != 50 || first.Next != "candidate-49" {
		t.Fatalf("wrong cursor or first page size: %q / %d", first.Next, len(first.Items))
	}
	query.Set("after", first.Next)
	next := requestJSONAuthed[alertPage](t, f.handler, f.admin, "GET", base+"?"+query.Encode(), nil, 200)
	if len(next.Items) != 2 || next.Items[0].ID != "candidate-50" || next.Next != "" {
		t.Fatalf("wrong second page: %+v", next)
	}
	assertWorkStatus(t, f.handler, f.admin, "GET", base+"?from=bad-date", nil, 400)
	assertWorkStatus(t, f.handler, f.admin, "GET", base+"/rules?page=0", nil, 400)
	assertWorkStatus(t, f.handler, f.admin, "POST", base+"/rules", map[string]any{"kind": "bad", "minutes": 1}, 400)
	assertWorkStatus(t, f.handler, f.admin, "POST", base+"/rules", map[string]any{"kind": domain.MonitorStalled, "minutes": 0}, 400)
	assertWorkStatus(t, f.handler, f.admin, "POST", base+"/rules", map[string]any{"kind": domain.MonitorStalled, "minutes": 10, "spaceId": "missing"}, 400)
	assertWorkStatus(t, f.handler, f.admin, "POST", base+"/rules", map[string]any{"kind": domain.MonitorStalled, "minutes": 10, "spaceId": f.other, "flowId": f.flow}, 400)
	assertWorkStatus(t, f.handler, f.admin, "POST", base+"/rules/status", map[string]any{"kind": domain.MonitorStalled}, 400)

	path := base + "/alerts/candidate-00"
	assertWorkStatus(t, f.handler, f.admin, "POST", path, map[string]any{"action": "snooze", "snoozeMinutes": 0}, 400)
	assertWorkStatus(t, f.handler, f.admin, "POST", path, map[string]any{"action": "snooze", "snoozeMinutes": 10, "note": "等待复核"}, 204)
	type details struct {
		Alert   domain.BusinessMonitorAlert
		History []domain.BusinessAuditEvent
	}
	snoozed := requestJSONAuthed[details](t, f.handler, f.admin, "GET", path, nil, 200)
	if snoozed.Alert.SnoozedUntil == nil || len(snoozed.History) != 1 || snoozed.History[0].Action != "monitor.snooze" {
		t.Fatalf("snooze did not persist with its history: %+v", snoozed)
	}
	assertWorkStatus(t, f.handler, f.admin, "POST", path, map[string]string{"action": "resolve"}, 400)
	assertWorkStatus(t, f.handler, f.admin, "POST", path, map[string]string{"action": "resolve", "note": "已核对"}, 204)
	assertWorkStatus(t, f.handler, f.admin, "POST", path, map[string]string{"action": "acknowledge"}, 409)
	closed := requestJSONAuthed[details](t, f.handler, f.admin, "GET", path, nil, 200)
	if closed.Alert.Status != "closed" || closed.Alert.SnoozedUntil != nil || len(closed.History) != 2 {
		t.Fatalf("resolution did not persist with its history: %+v", closed)
	}
}
