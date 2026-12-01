package business

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestBusinessConnectorAcceptedResponse(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required to run the generated business script")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/mcp" {
			var request struct {
				Method string `json:"method"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			switch request.Method {
			case "initialize":
				w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26"}}`))
			case "notifications/initialized":
				w.WriteHeader(http.StatusAccepted)
			case "tools/call":
				w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"structuredContent":{"checked":true}}}`))
			default:
				w.WriteHeader(http.StatusBadRequest)
			}
			return
		}
		if r.URL.Path == "/pending" {
			w.Header().Set("Location", "/jobs/fixture")
			w.WriteHeader(http.StatusAccepted)
			w.Write([]byte(`{"jobId":"fixture"}`))
			return
		}
		w.Write([]byte(`{"checked":true}`))
	}))
	defer server.Close()

	legacyScript := strings.Replace(nodeScript, acceptedResponse, legacyAcceptedResponse, 1)
	for _, tc := range []struct {
		name   string
		kind   string
		path   string
		legacy bool
	}{
		{name: "pending Agent", kind: "external_agent", path: "/pending"},
		{name: "pending API from a published snapshot", kind: "api", path: "/pending", legacy: true},
		{name: "completed Agent", kind: "external_agent", path: "/complete"},
		{name: "MCP notification in a published snapshot", kind: "mcp", path: "/mcp", legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := json.Marshal(scriptConfiguration{
				Node:       domain.BusinessNode{ID: "result", Type: tc.kind},
				Connection: Connection{Endpoint: server.URL + tc.path, Method: "POST", Operation: "check"},
			})
			if err != nil {
				t.Fatal(err)
			}
			header := "config_b64 = " + strconv.Quote(base64.StdEncoding.EncodeToString(cfg)) + "\n"
			script := header + nodeScript
			if tc.legacy {
				script = ConnectorScript(header + legacyScript)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, python, "-c", script)
			command.Dir = t.TempDir()
			command.Stdin = strings.NewReader("{}")
			out, err := command.CombinedOutput()
			artifact, readErr := os.ReadFile(filepath.Join(command.Dir, "luma", "result.json"))
			if tc.path == "/pending" {
				if err == nil || strings.TrimSpace(string(out)) != ConnectionAcceptedMarker || !os.IsNotExist(readErr) {
					t.Fatalf("unexpected pending output=%q, err=%v, artifact=%q, read error=%v", out, err, artifact, readErr)
				}
			} else if err != nil || readErr != nil || !bytes.Contains(artifact, []byte(`"checked": true`)) {
				t.Fatalf("unexpected completed output=%q, err=%v, artifact=%q, read error=%v", out, err, artifact, readErr)
			}
		})
	}
}
