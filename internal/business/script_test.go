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
	"sync/atomic"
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

	legacyScript := strings.Replace(nodeScript, configuredAcceptedResponse, legacyAcceptedResponse, 1)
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
			script, _, _ = ExternalAgentScript(script)
			script = "business_run_id = \"test-run\"\n" + script
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, python, "-c", script)
			command.Dir = t.TempDir()
			command.Stdin = strings.NewReader("{}")
			out, err := command.CombinedOutput()
			artifact, readErr := os.ReadFile(filepath.Join(command.Dir, "luma", "result.json"))
			if tc.path == "/pending" {
				if err == nil || !strings.Contains(string(out), ConnectionAcceptedMarker+"\n") || !os.IsNotExist(readErr) {
					t.Fatalf("unexpected pending output=%q, err=%v, artifact=%q, read error=%v", out, err, artifact, readErr)
				}
			} else if err != nil || readErr != nil || !bytes.Contains(artifact, []byte(`"checked": true`)) {
				t.Fatalf("unexpected completed output=%q, err=%v, artifact=%q, read error=%v", out, err, artifact, readErr)
			}
		})
	}
}

func TestBusinessConnectorResumesReceiptWithoutRepeatingPost(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required to run the generated business script")
	}
	var posts atomic.Int32
	var ready atomic.Bool
	polled := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPost:
			if len(r.Header.Get("Idempotency-Key")) != 64 {
				t.Error("missing stable external submission key")
			}
			posts.Add(1)
			w.WriteHeader(202)
			w.Write([]byte(`{"jobId":"fixture"}`))
		case http.MethodGet:
			if r.URL.Query().Get("jobId") != "fixture" {
				t.Error("status request lost the receipt")
			}
			if ready.Load() {
				w.Write([]byte(`{"status":"succeeded","result":{"checked":true}}`))
				return
			}
			w.Write([]byte(`{"status":"running"}`))
			select {
			case polled <- struct{}{}:
			default:
			}
		}
	}))
	defer server.Close()
	params, err := json.Marshal(scriptConfiguration{
		Node:       domain.BusinessNode{ID: "review", Type: "external_agent"},
		Connection: Connection{Kind: "external_agent", Endpoint: server.URL + "/start", Method: "POST", StatusEndpoint: server.URL + "/status"},
	})
	if err != nil {
		t.Fatal(err)
	}
	script := "business_run_id = \"luma-fixture-1\"\nconfig_b64 = " + strconv.Quote(base64.StdEncoding.EncodeToString(params)) + "\n" + nodeScript
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	workspace := t.TempDir()
	command := func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, python, "-c", script)
		cmd.Dir, cmd.Stdin = workspace, strings.NewReader("{}")
		return cmd
	}
	first := command()
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-polled:
	case <-ctx.Done():
		_ = first.Wait()
		t.Fatal("did not query the pending receipt")
	}
	if _, err := os.Stat(filepath.Join(workspace, "luma", "review.json")); !os.IsNotExist(err) {
		t.Fatal("published an artifact before the external result", err)
	}
	if err := first.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = first.Wait()
	ready.Store(true)
	if output, err := command().CombinedOutput(); err != nil {
		t.Fatalf("resume: %v: %s", err, output)
	}
	// A recovery worker can have the persisted receipt but no execution directory.
	recreated := command()
	recreated.Dir = t.TempDir()
	recreated.Args[2] = "recorded_external_job = \"fixture\"\nexternal_request_started = " + strconv.FormatInt(time.Now().Unix(), 10) + "\n" + script
	if output, err := recreated.CombinedOutput(); err != nil {
		t.Fatalf("resume from persisted receipt: %v: %s", err, output)
	}
	result, err := os.ReadFile(filepath.Join(workspace, "luma", "review.json"))
	if err != nil || !bytes.Contains(result, []byte(`"checked": true`)) || posts.Load() != 1 {
		t.Fatalf("resume output %s, error %v, POST calls %d", result, err, posts.Load())
	}
}
