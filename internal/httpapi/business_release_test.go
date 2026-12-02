package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/business"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestWorkBusinessScheduleNotificationsAndOriginalPermissions(t *testing.T) {
	t.Setenv("LUMAFLOW_ENABLED", "1")
	t.Setenv("LUMAFLOW_ALLOW_MEMBER_SPACE_CREATION", "1")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "business-release-test-session")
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
	owner, reviewer, other := makeUser("release-owner"), makeUser("release-reviewer"), makeUser("release-other")
	call := func(user domain.User, method, path string, body any, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := authedRequest(t, httptest.NewRequest(method, workAPI+path, bytes.NewReader(raw)), user)
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		h.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, want, response.Body)
		}
		return response
	}
	space := requestJSONAuthed[map[string]any](t, h, owner, "POST", workAPI+"/spaces", map[string]string{"name": "发布回归"}, 201)
	projectID := space["id"].(string)
	base := "/spaces/" + projectID
	call(owner, "PUT", base+"/member", map[string]string{"login": reviewer.LoginName, "role": "member"}, 200)
	publish := func(fields []domain.BusinessField) domain.BusinessRelease {
		t.Helper()
		flow := requestJSONAuthed[domain.BusinessFlow](t, h, owner, http.MethodPost, workAPI+"/flows", domain.BusinessFlow{
			ProjectID: projectID, Name: "材料复核", Fields: fields,
			Nodes: []domain.BusinessNode{{ID: "review", Name: "复核", Type: "approval", Assignee: reviewer.ID}},
		}, 200)
		return requestJSONAuthed[domain.BusinessRelease](t, h, owner, http.MethodPost,
			workAPI+"/flows/"+flow.ID+"/publish", map[string]int{"revision": flow.Revision}, 200)
	}
	var release = publish([]domain.BusinessField{{Key: "period", Label: "账期", Type: "text", Required: true}})
	t.Run("schedule lifecycle", func(t *testing.T) {
		path := base + "/schedules"
		request := map[string]any{
			"name": "每日复核", "releaseId": release.ID, "cron": " 30   9 * * * ", "timeZone": "Asia/Shanghai",
			"input": map[string]any{"period": "演示账期"},
		}
		call(reviewer, "POST", path, request, 403)
		call(other, "GET", path, nil, 403)
		for _, value := range []string{"Local", "Unknown/Zone"} {
			request["timeZone"] = value
			call(owner, "POST", path, request, 400)
		}
		request["timeZone"] = "Asia/Shanghai"
		request["releaseId"] = "missing-release"
		call(owner, "POST", path, request, 400)
		request["releaseId"] = release.ID
		request["input"] = map[string]any{}
		call(owner, "POST", path, request, 400)
		request["input"] = map[string]any{"period": "演示账期"}
		saved := requestJSONAuthed[domain.BusinessSchedule](t, h, owner, "POST", workAPI+path, request, 201)
		location, err := time.LoadLocation("Asia/Shanghai")
		if err != nil {
			t.Fatal(err)
		}
		local := saved.NextAt.In(location)
		if saved.Cron != "30 9 * * *" || saved.OwnerID != owner.ID || saved.ReleaseID != release.ID ||
			local.Hour() != 9 || local.Minute() != 30 || !saved.NextAt.After(time.Now()) {
			t.Fatalf("incorrect occurrence: %+v", saved)
		}
		before := requestJSONAuthed[[]domain.BusinessSchedule](t, h, owner, "GET", workAPI+path, nil, 200)
		if len(before) != 1 || before[0].Disabled {
			t.Fatalf("unexpected initial schedule state: %+v", before)
		}
		call(owner, "POST", path+"/missing/disable", nil, 404)
		call(owner, "POST", path+"/"+saved.ID+"/disable", nil, 204)
		call(owner, "POST", path+"/"+saved.ID+"/disable", nil, 204)
		paused := requestJSONAuthed[[]domain.BusinessSchedule](t, h, owner, "GET", workAPI+path, nil, 200)
		if len(paused) != 1 || !paused[0].Disabled {
			t.Fatal("disable must preserve the schedule")
		}
		call(owner, "POST", path+"/"+saved.ID+"/enable", nil, 204)
		resumed := requestJSONAuthed[[]domain.BusinessSchedule](t, h, owner, "GET", workAPI+path, nil, 200)
		if len(resumed) != 1 || resumed[0].Disabled || resumed[0].ID != saved.ID || !resumed[0].NextAt.After(time.Now()) {
			t.Fatal("enable must keep the same schedule and choose a future occurrence")
		}
		now := time.Now().UTC()
		for _, sample := range []struct {
			id, releaseID, wantError string
		}{
			{"removed-schedule-owner", release.ID, "发起人已失去工作空间权限"},
			{"removed-schedule-release", "no-release", "绑定的流程版本不可用"},
		} {
			due := domain.BusinessSchedule{
				ID: sample.id, ProjectID: projectID, OwnerID: other.ID, ReleaseID: sample.releaseID,
				Name: sample.id, Cron: "* * * * *", TimeZone: "UTC", NextAt: now.Add(-time.Minute),
			}
			if err := store.CreateBusinessSchedule(&due); err != nil {
				t.Fatal(err)
			}
			worker := &businessWorkflowHandlers{deps: &deps{repo: store}}
			worker.dispatchBusinessSchedules(now)
			rows, err := store.BusinessSchedules(projectID)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				if row.ID == sample.id && (row.LastError != sample.wantError || row.LastRunID != "" || !row.NextAt.After(now)) {
					t.Fatalf("blocked occurrence was not recorded: %+v", row)
				}
			}
		}
		runs, err := store.BusinessRuns(projectID)
		if err != nil || len(runs) != 0 {
			t.Fatalf("blocked schedules should never start a run: %+v, %v", runs, err)
		}
	})
	t.Run("notification replay and ownership", func(t *testing.T) {
		for i, status := range []string{"failed", "succeeded"} {
			id := domain.BusinessEngineID(fmt.Sprintf("notice-%d", i), 1)
			err := store.PutRun(domain.Run{
				ID: id, WorkflowID: release.ID, Status: status, WorkflowSnapshot: domain.WorkflowDefinition{
					ID: release.ID, ProjectID: projectID, Name: release.Definition.Name, Business: true, Version: 1,
				},
				ExecutionContext: domain.TelemetryContext{ResponsibleUserID: owner.ID, ProjectID: projectID},
				Events:           []domain.RunEvent{{ID: fmt.Sprintf("event-%d", i), Type: "run." + status, Timestamp: time.Now().UTC()}},
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		path := base + "/notifications"
		call(owner, "GET", path+"?after=invalid", nil, 400)
		call(other, "GET", path, nil, 403)
		notices := requestJSONAuthed[[]domain.BusinessNotification](t, h, owner, "GET", workAPI+path+"?after=0", nil, 200)
		if len(notices) != 2 || notices[0].Status != "failed" || notices[1].Status != "succeeded" || notices[0].ID >= notices[1].ID {
			t.Fatalf("unexpected replay: %+v", notices)
		}
		id := fmt.Sprintf("%d", notices[0].ID)
		call(reviewer, "POST", path+"/"+id+"/read", nil, 404)
		call(owner, "POST", path+"/invalid/read", nil, 404)
		call(owner, "POST", path+"/"+id+"/read", nil, 204)
		call(owner, "POST", path+"/"+id+"/read", nil, 204)
		updated := requestJSONAuthed[[]domain.BusinessNotification](t, h, owner, "GET", workAPI+path, nil, 200)
		if len(updated) != 2 || updated[1].ID != notices[0].ID || updated[1].ReadAt == nil {
			t.Fatalf("mark read must persist: %+v", updated)
		}
	})
	t.Run("original contents and visibility", func(t *testing.T) {
		docRelease := publish([]domain.BusinessField{{Key: "original", Label: "合同原件", Type: "document", Required: true}})
		original := []byte("%PDF-1.7\n%\x82\x93\n%%EOF\n")
		values, err := business.ValidateInput(docRelease.Definition, map[string]any{
			"original": map[string]any{"name": "合同.pdf", "base64": base64.StdEncoding.EncodeToString(original)},
		})
		if err != nil {
			t.Fatal(err)
		}
		input, documents := business.SeparateDocuments(values)
		run, err := store.ReserveBusinessRun(domain.BusinessRun{
			ID: "original-test", ProjectID: projectID, ReleaseID: docRelease.ID, OwnerID: owner.ID,
			Attempt: 1, RequestKey: "original-test", RequestHash: "request", Input: input, Documents: documents,
		}, docRelease.Definition, 0)
		if err != nil {
			t.Fatal(err)
		}
		path := "/runs/" + run.ID + "/documents/"
		call(other, "GET", path+"original?attempt=1", nil, 403)
		call(owner, "GET", path+"original?attempt=2", nil, 404)
		call(owner, "GET", path+"missing?attempt=1", nil, 404)
		response := call(reviewer, "GET", path+"original?attempt=1", nil, 200)
		if !bytes.Equal(response.Body.Bytes(), original) || response.Header().Get("Cache-Control") != "no-store" ||
			response.Header().Get("Content-Type") != "application/octet-stream" {
			t.Fatal("download must preserve the original bytes")
		}
		disposition, params, err := mime.ParseMediaType(response.Header().Get("Content-Disposition"))
		if err != nil || disposition != "attachment" || params["filename"] != "合同.pdf" {
			t.Fatalf("incorrect disposition: %s, %v", disposition, err)
		}
	})
}
