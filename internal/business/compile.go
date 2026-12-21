package business

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
)

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
var envName = regexp.MustCompile(`^LUMAFLOW_SECRET_[A-Z0-9_]+$`)

const (
	RequestLimit    = 180 * 1024
	attachmentLimit = 64 * 1024
)

type Connection = domain.BusinessConnection

func LoadConnections(path string, allowHTTP bool) ([]Connection, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var connections []Connection
	if err := json.Unmarshal(data, &connections); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i, conn := range connections {
		normalized, err := ValidateConnection(conn, allowHTTP)
		if err != nil {
			return nil, err
		}
		if seen[normalized.ID] {
			return nil, fmt.Errorf("连接 %q 的标识重复", normalized.ID)
		}
		seen[normalized.ID] = true
		connections[i] = normalized
	}
	return connections, nil
}

// ValidateConnection is shared by deployment configuration and workspace registration.
func ValidateConnection(conn Connection, allowHTTP bool) (Connection, error) {
	conn.Name, conn.Endpoint = strings.TrimSpace(conn.Name), strings.TrimSpace(conn.Endpoint)
	conn.Operation, conn.Model = strings.TrimSpace(conn.Operation), strings.TrimSpace(conn.Model)
	conn.StatusEndpoint = strings.TrimSpace(conn.StatusEndpoint)
	conn.Secret = SecretReference(strings.TrimSpace(conn.Secret))
	conn.Method = strings.ToUpper(strings.TrimSpace(conn.Method))
	endpoint, err := url.Parse(conn.Endpoint)
	if !identifier.MatchString(conn.ID) || conn.Name == "" || len([]rune(conn.Name)) > 100 ||
		len(conn.Endpoint) > 2000 || err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.Fragment != "" ||
		(endpoint.Scheme != "https" && !(allowHTTP && endpoint.Scheme == "http")) {
		return conn, fmt.Errorf("请检查连接名称和服务地址")
	}
	if conn.Secret != "" && (len(conn.Secret) > 100 || !envName.MatchString(conn.Secret)) {
		return conn, fmt.Errorf("凭证引用需以 LUMAFLOW_SECRET_ 开头")
	}
	switch conn.Kind {
	case "api", "external_agent":
		if conn.Method == "" {
			conn.Method = "POST"
		}
		if conn.Method != "GET" && conn.Method != "POST" {
			return conn, fmt.Errorf("连接只支持 GET 或 POST")
		}
		conn.Operation, conn.Model = "", ""
	case "mcp":
		if conn.Operation == "" || len(conn.Operation) > 160 {
			return conn, fmt.Errorf("请填写有效的 MCP 工具名")
		}
		conn.Method, conn.Model = "", ""
	case "llm":
		if conn.Model == "" || len(conn.Model) > 160 {
			return conn, fmt.Errorf("请填写有效的模型名")
		}
		conn.Method, conn.Operation = "", ""
	default:
		return conn, fmt.Errorf("请选择连接类型")
	}
	if conn.StatusEndpoint != "" {
		status, err := url.Parse(conn.StatusEndpoint)
		if conn.Kind != "external_agent" || conn.Method != "POST" || len(conn.StatusEndpoint) > 2000 ||
			err != nil || status.User != nil || status.Fragment != "" || status.RawQuery != "" ||
			status.Scheme != endpoint.Scheme || !strings.EqualFold(status.Host, endpoint.Host) {
			return conn, fmt.Errorf("状态查询地址须与 Agent 的 POST 地址同源，且不带查询参数")
		}
	}
	return conn, nil
}

func VisibleConnections(connections []Connection, projectID string) []Connection {
	out := []Connection{}
	for _, conn := range connections {
		if len(conn.Projects) == 0 {
			out = append(out, conn)
			continue
		}
		for _, project := range conn.Projects {
			if project == projectID {
				out = append(out, conn)
				break
			}
		}
	}
	return out
}

func ValidateDraft(flow domain.BusinessFlow) error {
	if strings.TrimSpace(flow.Name) == "" || len([]rune(flow.Name)) > 100 {
		return fmt.Errorf("请填写 1–100 字的流程名称")
	}
	if len(flow.Fields) > 32 || len(flow.Nodes) > 40 {
		return fmt.Errorf("每条流程最多 32 个表单字段和 40 个节点")
	}
	keys := map[string]bool{}
	for _, field := range flow.Fields {
		if !identifier.MatchString(field.Key) || field.Key == "input" || keys[field.Key] || strings.TrimSpace(field.Label) == "" {
			return fmt.Errorf("表单字段 %q 的名称或标识无效", field.Label)
		}
		switch field.Width {
		case "", "full", "half":
		default:
			return fmt.Errorf("「%s」的字段宽度请选择整行或半行", field.Label)
		}
		switch field.Type {
		case "text", "number", "date", "boolean", "attachment", "document":
		case "enum":
			seen := map[string]bool{}
			if len(field.Options) == 0 || len(field.Options) > 30 {
				return fmt.Errorf("请为「%s」填写 1–30 个选项", field.Label)
			}
			for _, option := range field.Options {
				if strings.TrimSpace(option) == "" || seen[option] || len([]rune(option)) > 100 {
					return fmt.Errorf("「%s」的选项需要唯一且不能为空", field.Label)
				}
				seen[option] = true
			}
		default:
			return fmt.Errorf("表单字段 %q 的类型无效", field.Label)
		}
		keys[field.Key] = true
	}
	return nil
}

type Catalog struct {
	Connections []Connection
	CanApprove  func(int64) bool
	Shared      map[string]SharedResourceSnapshot
	SandboxID   string
	Subflow     func(string) (domain.BusinessRelease, error)
}

type SharedResourceSnapshot struct {
	Pin        string
	Connection Connection
	Parameters map[string]any
}

func (c Catalog) Compile(flow domain.BusinessFlow) (domain.WorkflowDefinition, error) {
	if err := ValidateDraft(flow); err != nil {
		return domain.WorkflowDefinition{}, err
	}
	wf := domain.WorkflowDefinition{
		Business: true, ID: fmt.Sprintf("%s-v%d", flow.ID, flow.Version), Name: flow.Name,
		Version: flow.Version, Status: "published", ProjectID: flow.ProjectID, SandboxProfileID: c.SandboxID,
	}
	if len(flow.Nodes) == 0 {
		return wf, fmt.Errorf("至少添加一个节点")
	}
	nodes := map[string]domain.BusinessNode{}
	branches := map[string]map[string]bool{}
	for _, node := range flow.Nodes {
		if _, used := nodes[node.ID]; used || node.ID == "input" || !identifier.MatchString(node.ID) || strings.TrimSpace(node.Name) == "" {
			return wf, fmt.Errorf("节点 %q 的名称或标识无效", node.Name)
		}
		nodes[node.ID] = node
		if node.Type == "condition" {
			branches[node.ID] = map[string]bool{}
		}
	}
	fields := map[string]bool{}
	for _, field := range flow.Fields {
		fields[field.Key] = true
	}
	allowed := map[string]Connection{}
	for _, conn := range VisibleConnections(c.Connections, flow.ProjectID) {
		allowed[conn.ID] = conn
	}
	for _, node := range flow.Nodes {
		sources := map[string]bool{}
		for _, parent := range node.After {
			source, exists := nodes[parent]
			if !exists || parent == node.ID || sources[parent] {
				return wf, fmt.Errorf("节点 %q 的上游步骤无效", node.Name)
			}
			sources[parent] = true
			when := "success"
			if source.Type == "condition" {
				if len(node.After) != 1 || (node.Route != "true" && node.Route != "false") {
					return wf, fmt.Errorf("节点 %q 需要选择条件的命中或默认路线", node.Name)
				}
				when = "branch:" + node.Route
				branches[parent][node.Route] = true
			} else if node.Route != "" {
				return wf, fmt.Errorf("节点 %q 只能在条件节点之后选择路线", node.Name)
			}
			wf.Edges = append(wf.Edges, domain.WorkflowEdge{ID: parent + "-" + node.ID, Source: parent, Target: node.ID, When: when})
		}
		if len(node.After) == 0 && node.Route != "" {
			return wf, fmt.Errorf("节点 %q 缺少对应的条件节点", node.Name)
		}
		if len(node.Mapping)+len(node.Constants) > 32 || len(node.Prompt) > 8000 {
			return wf, fmt.Errorf("节点 %q 的映射或任务说明过长", node.Name)
		}
		if len(node.Constants) > 0 && node.Type != "subflow" {
			return wf, fmt.Errorf("节点「%s」不支持静态输入", node.Name)
		}
		for key, ref := range node.Mapping {
			if !identifier.MatchString(key) || !validRef(ref, fields, sources) {
				return wf, fmt.Errorf("节点 %q 的输入映射 %q 无效", node.Name, key)
			}
		}
		spec := domain.WorkflowNode{ID: node.ID, Name: strings.TrimSpace(node.Name), Type: "script", ScriptLanguage: "python", MaxAttempts: 1, OnFailure: "fail"}
		var conn Connection
		shared, sharedFound := c.Shared[node.Config]
		switch node.Type {
		case "subflow":
			if c.Subflow == nil || node.Config == "" {
				return wf, fmt.Errorf("节点「%s」需要选择已发布的子流程版本", node.Name)
			}
		case "approval":
			if !c.validReviewers(node) {
				return wf, fmt.Errorf("节点 %q 需要指定工作空间中的审批人", node.Name)
			}
			spec.Type, spec.TaskPrompt = "approval", node.Prompt
		case "script":
			if node.Config != "summary" && node.Config != "negative_balances" {
				return wf, fmt.Errorf("节点 %q 需要选择脚本模板", node.Name)
			}
			if node.Config == "negative_balances" && node.Mapping["file"] == "" {
				return wf, fmt.Errorf("节点 %q 需要映射 CSV 文件", node.Name)
			}
		case "condition":
			if !validRef(node.Field, fields, sources) || strings.TrimSpace(node.Equals) == "" {
				return wf, fmt.Errorf("节点 %q 需要指定比较字段和条件值", node.Name)
			}
		case "api", "external_agent", "mcp", "llm":
			conn = allowed[node.Config]
			if sharedFound {
				conn = shared.Connection
			}
			if conn.Kind != node.Type {
				return wf, fmt.Errorf("节点 %q 需要选择已授权的连接", node.Name)
			}
			spec.BusinessSecret = conn.Secret
		default:
			return wf, fmt.Errorf("节点 %q 的类型无效", node.Name)
		}
		if sharedFound && conn.Kind == node.Type {
			if wf.BusinessResourcePins == nil {
				wf.BusinessResourcePins = map[string]string{}
			}
			wf.BusinessResourcePins[node.Config] = shared.Pin
		}
		if spec.Type != "approval" {
			spec.ArtifactOutputs = []domain.ArtifactContract{{Name: node.ID + "-result", Path: "luma/" + node.ID + ".json", MediaType: "application/json", Required: true}}
		}
		if spec.Type == "script" {
			spec.Script = businessNodeScript(scriptConfiguration{Node: node, Connection: conn, Defaults: shared.Parameters})
		}
		wf.Nodes = append(wf.Nodes, spec)
	}
	for id, routes := range branches {
		if !routes["true"] || !routes["false"] {
			return wf, fmt.Errorf("条件节点 %q 需要同时连接命中和默认路线", nodes[id].Name)
		}
	}
	done := map[string]bool{}
	for range nodes {
		for id, node := range nodes {
			if dependenciesComplete(node.After, done) {
				done[id] = true
			}
		}
	}
	if len(done) != len(nodes) {
		return wf, fmt.Errorf("流程中有循环，请检查前置节点")
	}
	return c.expandSubflows(flow, wf)
}

func dependenciesComplete(sources []string, done map[string]bool) bool {
	for _, source := range sources {
		if !done[source] {
			return false
		}
	}
	return true
}

func validRef(ref string, fields, sources map[string]bool) bool {
	scope, key, ok := strings.Cut(ref, ".")
	if !ok || !identifier.MatchString(key) {
		return false
	}
	if scope == "input" {
		return fields[key]
	}
	return sources[scope]
}

func ValidateInput(flow domain.BusinessFlow, input map[string]any) (map[string]any, error) {
	accepted := make(map[string]any, len(flow.Fields))
	documentBytes := 0
	for _, field := range flow.Fields {
		value, exists := input[field.Key]
		if !exists || value == nil || value == "" {
			if field.Required {
				return nil, fmt.Errorf("请填写「%s」", field.Label)
			}
			continue
		}
		valid := false
		switch v := value.(type) {
		case string:
			if field.Type == "text" {
				valid = len(v) <= 12000
			}
			if field.Type == "enum" {
				valid = slices.Contains(field.Options, v)
			}
			if field.Type == "date" {
				_, err := time.Parse("2006-01-02", v)
				valid = err == nil
			}
		case float64:
			valid = field.Type == "number"
		case bool:
			valid = field.Type == "boolean"
		case map[string]any:
			if field.Type == "document" {
				doc, err := validateDocument(field, v)
				if err != nil {
					return nil, err
				}
				documentBytes += doc.Size
				if documentBytes > MaxDocumentBytes {
					return nil, fmt.Errorf("合同原件合计不能超过 5 MiB")
				}
				accepted[field.Key] = doc
				continue
			}
			if field.Type != "attachment" {
				break
			}
			name, hasName := v["name"].(string)
			content, hasText := v["text"].(string)
			if !hasName || !hasText || len(v) != 2 || strings.TrimSpace(name) == "" || len(name) > 160 {
				return nil, fmt.Errorf("请检查「%s」的文件名和附件格式", field.Label)
			}
			if len(content) > attachmentLimit {
				return nil, fmt.Errorf("「%s」的文件超过 64 KB，请选用较小的文件", field.Label)
			}
			lowerName := strings.ToLower(strings.TrimSpace(name))
			pdfHeader := strings.Index(content, "%PDF-")
			if strings.HasSuffix(lowerName, ".pdf") || strings.HasSuffix(lowerName, ".doc") || strings.HasSuffix(lowerName, ".docx") ||
				(pdfHeader >= 0 && pdfHeader < 1024) || !utf8.ValidString(content) ||
				strings.ContainsFunc(content, func(r rune) bool {
					return r < ' ' && r != '\t' && r != '\n' && r != '\r'
				}) {
				return nil, fmt.Errorf("「%s」仅支持 UTF-8 文本或 CSV", field.Label)
			}
			valid = true
		}
		if !valid {
			return nil, fmt.Errorf("「%s」的内容格式不正确", field.Label)
		}
		accepted[field.Key] = value
	}
	// Match the JSON request limit without counting Go's optional HTML escaping.
	// This also checks the combined form when resubmission retains old files.
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	values, _ := SeparateDocuments(accepted)
	if err := encoder.Encode(values); err != nil {
		return nil, fmt.Errorf("请检查表单内容")
	}
	if encoded.Len()-1 > RequestLimit {
		return nil, fmt.Errorf("表单超过 180 KiB，请缩小附件")
	}
	return accepted, nil
}

func (c Catalog) validReviewers(n domain.BusinessNode) bool {
	switch n.ApprovalMode {
	case "", "single":
		if len(n.Assignees) != 0 {
			return false
		}
		switch n.ApprovalSource {
		case "":
			return n.Assignee > 0 && c.CanApprove(n.Assignee)
		case "space_owner", "flow_owner", "initiator":
			return n.Assignee == 0
		}
	case "all", "any":
		if n.Assignee != 0 || n.ApprovalSource != "" || len(n.Assignees) < 2 || len(n.Assignees) > 20 {
			return false
		}
		seen := map[int64]bool{}
		for _, id := range n.Assignees {
			if id <= 0 || seen[id] || !c.CanApprove(id) {
				return false
			}
			seen[id] = true
		}
		return true
	}
	return false
}
