//go:build lumaflow

package web

import (
	"errors"
	"io/fs"
	"testing"
)

func TestLumaFlowAssetBoundary(t *testing.T) {
	for _, file := range []string{"workbench/index.html", "workbench/app.js", "workbench/style.css", "index.html", "app.js", "login.html"} {
		if _, err := fs.Stat(Files, file); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"monaco", "vscode-web", "vscode.html", "vscode.js", "extensions"} {
		if _, err := fs.Stat(Files, file); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("unexpected asset %s: %v", file, err)
		}
	}
}
