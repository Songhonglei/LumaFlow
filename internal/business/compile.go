package business

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
)

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
var envName = regexp.MustCompile(`^LUMALOOP_SECRET_[A-Z0-9_]+$`)

type Connection struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Endpoint  string   `json:"endpoint"`
	Method    string   `json:"method,omitempty"`
	Secret    string   `json:"secretEnv,omitempty"`
	Operation string   `json:"operation,omitempty"`
	Model     string   `json:"model,omitempty"`
	Projects  []string `json:"projects,omitempty"`
}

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
	for i := range connections {
		conn := &connections[i]
		endpoint, err := url.Parse(conn.Endpoint)
		if !identifier.MatchString(conn.ID) || seen[conn.ID] || conn.Name == "" || err != nil ||
			endpoint.Hostname() == "" || endpoint.User != nil || endpoint.Fragment != "" ||
			(endpoint.Scheme != "https" && !(allowHTTP && endpoint.Scheme == "http")) {
			return nil, fmt.Errorf("连接 %q 的名称、标识或访问地址无效", conn.ID)
		}
		if conn.Secret != "" && !envName.MatchString(conn.Secret) {
			return nil, fmt.Errorf("连接 %q 的凭证引用无效", conn.ID)
		}
		switch conn.Kind {
		case "api", "external_agent":
			if conn.Method == "" {
				conn.Method = "POST"
			}
			if conn.Method != "GET" && conn.Method != "POST" {
				return nil, fmt.Errorf("连接 %q 只支持 GET 或 POST", conn.ID)
			}
		case "mcp":
			if conn.Operation == "" {
				return nil, fmt.Errorf("连接 %q 缺少 MCP 工具名称", conn.ID)
			}
		case "llm":
			if conn.Model == "" {
				return nil, fmt.Errorf("连接 %q 缺少模型名称", conn.ID)
			}
		default:
			return nil, fmt.Errorf("连接 %q 的类型无效", conn.ID)
		}
		seen[conn.ID] = true
	}
	return connections, nil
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
		switch field.Type {
		case "text", "number", "date", "boolean", "attachment":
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
	CanRunAgent func(string) bool
	SandboxID   string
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
		if len(node.Mapping) > 32 || len(node.Prompt) > 8000 {
			return wf, fmt.Errorf("节点 %q 的映射或任务说明过长", node.Name)
		}
		for key, ref := range node.Mapping {
			if !identifier.MatchString(key) || !validRef(ref, fields, sources) {
				return wf, fmt.Errorf("节点 %q 的输入映射 %q 无效", node.Name, key)
			}
		}
		spec := domain.WorkflowNode{ID: node.ID, Name: strings.TrimSpace(node.Name), Type: "script", ScriptLanguage: "python", MaxAttempts: 1, OnFailure: "fail"}
		var conn Connection
		switch node.Type {
		case "approval":
			if node.Assignee <= 0 || !c.CanApprove(node.Assignee) {
				return wf, fmt.Errorf("节点 %q 需要指定工作空间中的审批人", node.Name)
			}
			spec.Type, spec.TaskPrompt = "approval", node.Prompt
		case "agent":
			if !c.CanRunAgent(node.Config) {
				return wf, fmt.Errorf("节点 %q 需要选择可用的 Agent 角色", node.Name)
			}
			spec.Type, spec.AgentID, spec.TaskPrompt = "agent", node.Config, node.Prompt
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
			if conn.Kind != node.Type {
				return wf, fmt.Errorf("节点 %q 需要选择已授权的连接", node.Name)
			}
			spec.BusinessSecret = conn.Secret
		default:
			return wf, fmt.Errorf("节点 %q 的类型无效", node.Name)
		}
		if spec.Type != "approval" {
			spec.ArtifactOutputs = []domain.ArtifactContract{{Name: node.ID + "-result", Path: "luma/" + node.ID + ".json", MediaType: "application/json", Required: true}}
		}
		if spec.Type == "script" {
			config, _ := json.Marshal(scriptConfiguration{Node: node, Connection: conn})
			spec.Script = "config_b64 = " + strconv.Quote(base64.StdEncoding.EncodeToString(config)) + "\n" + nodeScript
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
	return wf, nil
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
			content, _ := v["text"].(string)
			name, _ := v["name"].(string)
			valid = field.Type == "attachment" && name != "" && len(name) <= 160 && len(content) <= 64*1024 && len(v) == 2
		}
		if !valid {
			return nil, fmt.Errorf("「%s」的内容格式不正确", field.Label)
		}
		accepted[field.Key] = value
	}
	encoded, _ := json.Marshal(accepted)
	if len(encoded) > 75*1024 {
		return nil, fmt.Errorf("表单内容过大，请缩小附件")
	}
	return accepted, nil
}
