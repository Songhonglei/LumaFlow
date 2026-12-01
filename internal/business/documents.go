package business

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"

	"agentflow/internal/domain"
)

const (
	MaxDocumentBytes      = 5 * 1024 * 1024
	DocumentRequestLimit  = 8 * 1024 * 1024
	DocumentRequestHeader = "X-LumaFlow-Documents"
)

func validateDocument(field domain.BusinessField, value map[string]any) (domain.BusinessDocument, error) {
	name, hasName := value["name"].(string)
	encoded, hasContent := value["base64"].(string)
	name = strings.TrimSpace(name)
	invalid := fmt.Errorf("请为「%s」选择有效的 PDF 或 DOCX 原件", field.Label)
	if !hasName || !hasContent || len(value) != 2 || name == "" || len(name) > 160 ||
		strings.ContainsAny(name, "/\\") || strings.ContainsFunc(name, unicode.IsControl) {
		return domain.BusinessDocument{}, invalid
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(MaxDocumentBytes) {
		return domain.BusinessDocument{}, fmt.Errorf("「%s」超过 5 MiB", field.Label)
	}
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(data) == 0 {
		return domain.BusinessDocument{}, invalid
	}
	if len(data) > MaxDocumentBytes {
		return domain.BusinessDocument{}, fmt.Errorf("「%s」超过 5 MiB", field.Label)
	}
	lower := strings.ToLower(name)
	media := ""
	switch {
	case strings.HasSuffix(lower, ".pdf") && bytes.HasPrefix(data, []byte("%PDF-")) &&
		bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")):
		media = "application/pdf"
	case strings.HasSuffix(lower, ".docx") && isWordDocument(data):
		media = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	default:
		return domain.BusinessDocument{}, invalid
	}
	sum := sha256.Sum256(data)
	return domain.BusinessDocument{
		FieldKey: field.Key, Name: name, Size: len(data), SHA256: hex.EncodeToString(sum[:]), MediaType: media, Data: data,
	}, nil
}

func isWordDocument(data []byte) bool {
	doc, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(doc.File) > 10000 || !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return false
	}
	var types, relations, body bool
	for _, part := range doc.File {
		switch part.Name {
		case "[Content_Types].xml":
			types = true
		case "_rels/.rels":
			relations = true
		case "word/document.xml":
			body = true
		case "word/vbaProject.bin":
			return false
		}
	}
	return types && relations && body
}

// SeparateDocuments keeps the engine input and task summaries compact. Only
// metadata is available as workflow input, and original bytes stay in MySQL.
func SeparateDocuments(input map[string]any) (map[string]any, []domain.BusinessDocument) {
	values := make(map[string]any, len(input))
	var documents []domain.BusinessDocument
	for key, value := range input {
		if document, ok := value.(domain.BusinessDocument); ok {
			documents = append(documents, document)
			value = map[string]any{"name": document.Name, "size": document.Size, "sha256": document.SHA256, "mediaType": document.MediaType}
		}
		values[key] = value
	}
	return values, documents
}
