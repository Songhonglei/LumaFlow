package business

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"testing"

	"agentflow/internal/domain"
)

func TestBusinessDocumentsKeepOriginalAndExposeOnlyMetadata(t *testing.T) {
	var archive bytes.Buffer
	zipper := zip.NewWriter(&archive)
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "word/document.xml"} {
		part, err := zipper.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write([]byte("<test/>"))
	}
	if err := zipper.Close(); err != nil {
		t.Fatal(err)
	}
	flow := domain.BusinessFlow{Fields: []domain.BusinessField{{Key: "contract", Label: "合同原件", Type: "document", Required: true}}}
	for _, tc := range []struct {
		name string
		data []byte
		ok   bool
	}{
		{"合同.pdf", []byte("%PDF-1.7\n%\x82\x93\n%%EOF\n"), true},
		{"合同.docx", archive.Bytes(), true},
		{"合同.pdf", archive.Bytes(), false},
		{"../合同.pdf", []byte("%PDF-1.7\n%%EOF\n"), false},
		{"合同.docx", []byte("not an archive"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := map[string]any{"contract": map[string]any{"name": tc.name, "base64": base64.StdEncoding.EncodeToString(tc.data)}}
			values, err := ValidateInput(flow, input)
			if (err == nil) != tc.ok {
				t.Fatalf("validation: %v", err)
			}
			if !tc.ok {
				return
			}
			metadata, documents := SeparateDocuments(values)
			doc := documents[0]
			pm := metadata["contract"].(map[string]any)
			if !bytes.Equal(doc.Data, tc.data) || pm["base64"] != nil || pm["sha256"] != doc.SHA256 {
				t.Fatal("bad original or metadata")
			}
		})
	}
}
