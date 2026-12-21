package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"github.com/gorilla/websocket"
)

func TestBusinessServerBoundary(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	t.Setenv("AGENTFLOW_LOCAL_LOGIN_USER", "")
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := engine.New(store, runtime.NewManager(t.TempDir()))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	router, bg := NewBusinessServer(ctx, store, e, "", "", BackgroundOptions{RecoveryGate: make(chan struct{})})
	defer bg.Stop()
	if bg.scheduler != nil || e.FindBranchMR != nil || e.SelectSOPSandbox != nil || e.GenerateSOPWorkBranch != nil {
		t.Fatal("development services attached to the business server")
	}
	if bg.runnerControls == nil || e.WorkspaceCheckpointTransport == nil {
		t.Fatal("missing runner transport")
	}
	routes := map[string]bool{}
	for _, r := range router.Routes() {
		routes[r.Method+" "+r.Path] = true
	}
	for _, path := range []string{"GET /studio", "GET /api/auth/current", "GET /api/agents", "GET /api/projects", "GET /api/work/v1/session", "POST /api/runners/tasks/:id/complete", "POST /runners/knowledge/mcp"} {
		if !routes[path] {
			t.Errorf("missing %s", path)
		}
	}
	for _, path := range []string{"GET /api/runs", "GET /api/workflows", "GET /api/issues", "POST /api/projects", "GET /api/assistant/sessions", "GET /api/sync/config", "POST /mcp", "PUT /runners/previews/:previewId/content", "POST /internal/agent-tools/:token/mcp"} {
		if routes[path] {
			t.Errorf("unexpected %s", path)
		}
	}
	for path, status := range map[string]int{"/?space=test": 307, "/work/": 200, "/api/health": 200, "/studio": 403, "/api/runs": 403, "/internal/unknown": 404, "/vscode.html": 404, "/vscode-web/out/vs/loader.js": 404, "/extensions/agentflow-workspace/package.json": 404} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Errorf("%s: got %d, want %d", path, w.Code, status)
		}
		if status == 307 && w.Header().Get("Location") != "/work/?space=test" {
			t.Errorf("redirect: %s", w.Header().Get("Location"))
		}
	}

	// Runners still connect, but cannot dispatch development chat tools.
	_, token := registerTestRunner(t, router)
	server := httptest.NewServer(router)
	defer server.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/runners/connect", http.Header{"Authorization": {"Bearer " + token}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := ws.WriteJSON(runnerControlMessage{Type: "agent_tool.request", RequestID: "tool", ToolRequest: &domain.RunnerToolRequest{}}); err != nil {
		t.Fatal(err)
	}
	var reply runnerControlMessage
	if err := ws.ReadJSON(&reply); err != nil || reply.ToolResponse == nil || reply.ToolResponse.Error != "invalid conversation gateway" {
		t.Fatalf("unexpected tool response: %+v %v", reply, err)
	}
}
