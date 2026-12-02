package business

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"agentflow/internal/domain"
)

const maxExpandedNodes = 160

func subflowID(parent, id string) string {
	digest := sha256.Sum256([]byte(parent + ":" + id))
	return fmt.Sprintf("sub_%x", digest[:16])
}

func remapReferences(refs map[string]string, names map[string]string) map[string]string {
	out := make(map[string]string, len(refs))
	for key, ref := range refs {
		out[key] = remapReference(ref, names)
	}
	return out
}

func remapReference(ref string, names map[string]string) string {
	scope, key, found := strings.Cut(ref, ".")
	if name, ok := names[scope]; found && ok {
		return name + "." + key
	}
	return ref
}

func subflowStep(def domain.BusinessNode, cfg scriptConfiguration) domain.WorkflowNode {
	return domain.WorkflowNode{
		ID: def.ID, Name: def.Name, Type: "script", ScriptLanguage: "python",
		Script: businessNodeScript(cfg), MaxAttempts: 1, OnFailure: "fail",
		ArtifactOutputs: []domain.ArtifactContract{{Name: def.ID + "-result", Path: "luma/" + def.ID + ".json",
			MediaType: "application/json", Required: true}},
	}
}

func (c Catalog) expandSubflows(flow domain.BusinessFlow, wf domain.WorkflowDefinition) (domain.WorkflowDefinition, error) {
	for _, node := range flow.Nodes {
		if node.Type == "subflow" {
			return c.expandedWorkflow(flow, wf)
		}
	}
	return wf, nil
}

func (c Catalog) expandedWorkflow(flow domain.BusinessFlow, wf domain.WorkflowDefinition) (domain.WorkflowDefinition, error) {
	starts := map[string]string{}
	steps := []domain.WorkflowNode{}
	defs := []domain.BusinessNode{}
	internalEdges := []domain.WorkflowEdge{}
	for i, node := range flow.Nodes {
		if node.Type != "subflow" {
			steps = append(steps, wf.Nodes[i])
			defs = append(defs, node)
			continue
		}
		release, err := c.Subflow(node.Config)
		if err != nil || release.Number < 1 || release.ProjectID != flow.ProjectID {
			return wf, fmt.Errorf("节点「%s」的子流程版本不可用或未获授权", node.Name)
		}
		if release.FlowID == flow.ID || slices.Contains(release.Workflow.BusinessSubflows, flow.ID) {
			return wf, fmt.Errorf("节点「%s」不能循环调用流程", node.Name)
		}
		child := release.Workflow
		if len(steps)+len(child.Nodes)+2 > maxExpandedNodes {
			return wf, fmt.Errorf("展开子流程后最多支持 %d 个节点", maxExpandedNodes)
		}
		wf.BusinessSubflows = append(wf.BusinessSubflows, release.FlowID)
		wf.BusinessSubflows = append(wf.BusinessSubflows, child.BusinessSubflows...)
		entry := subflowID(node.ID, "input")
		starts[node.ID] = entry
		input := node
		input.ID, input.Type, input.Name = entry, "subflow_input", "输入 · "+node.Name
		input.Config, input.Outputs = "", nil
		if err := validateChildMappings(node, release.Definition.Fields); err != nil {
			return wf, err
		}
		steps = append(steps, subflowStep(input, scriptConfiguration{Node: input, InputFields: release.Definition.Fields}))
		defs = append(defs, input)
		names := map[string]string{}
		for _, step := range child.Nodes {
			names[step.ID] = subflowID(node.ID, step.ID)
		}
		incoming, outgoing := map[string]bool{}, map[string]bool{}
		for _, edge := range child.Edges {
			incoming[edge.Target], outgoing[edge.Source] = true, true
			internalEdges = append(internalEdges, subflowEdge(names[edge.Source], names[edge.Target], edge.When))
		}
		childDefinitions := release.Definition.Nodes
		if len(child.BusinessExecutionNodes) != 0 {
			childDefinitions = child.BusinessExecutionNodes
		}
		for i, def := range childDefinitions {
			if i >= len(child.Nodes) || child.Nodes[i].ID != def.ID {
				return wf, fmt.Errorf("节点「%s」引用的子流程快照不完整", node.Name)
			}
			if def.Type == "approval" && !c.CanApprove(def.Assignee) {
				return wf, fmt.Errorf("节点「%s」的审批人已不可用，请重新发布子流程", node.Name)
			}
			step, err := scopedSubflowStep(&wf, child, node, child.Nodes[i], names, entry)
			if err != nil {
				return wf, err
			}
			if !incoming[def.ID] {
				internalEdges = append(internalEdges, subflowEdge(entry, step.ID, "success"))
			}
			if !outgoing[def.ID] {
				internalEdges = append(internalEdges, subflowEdge(step.ID, node.ID, "success"))
			}
			def.ID, def.Name = step.ID, step.Name
			defs, steps = append(defs, def), append(steps, step)
		}
		output := node
		output.Mapping = remapReferences(node.Outputs, names)
		resultSources := map[string]bool{}
		for _, def := range release.Definition.Nodes {
			resultSources[def.ID] = def.Type != "approval" && def.Type != "agent"
		}
		for key, ref := range node.Outputs {
			if !identifier.MatchString(key) || !validRef(ref, nil, resultSources) {
				return wf, fmt.Errorf("节点「%s」的输出映射无效", node.Name)
			}
		}
		steps, defs = append(steps, subflowStep(output, scriptConfiguration{Node: output})), append(defs, node)
	}
	if len(steps) > maxExpandedNodes {
		return wf, fmt.Errorf("展开子流程后最多支持 %d 个节点", maxExpandedNodes)
	}
	for i, edge := range wf.Edges {
		if entry := starts[edge.Target]; entry != "" {
			wf.Edges[i] = subflowEdge(edge.Source, entry, edge.When)
		}
	}
	wf.Edges = append(wf.Edges, internalEdges...)
	byID := make(map[string]int, len(defs))
	for i := range defs {
		if _, exists := byID[defs[i].ID]; exists {
			return wf, fmt.Errorf("展开子流程后出现重复节点编号，请重新创建冲突节点")
		}
		byID[defs[i].ID] = i
		defs[i].After, defs[i].Route = nil, ""
	}
	for _, edge := range wf.Edges {
		d := &defs[byID[edge.Target]]
		d.After = append(d.After, edge.Source)
		if route, ok := strings.CutPrefix(edge.When, "branch:"); ok {
			d.Route = route
		}
	}
	slices.Sort(wf.BusinessSubflows)
	wf.BusinessSubflows = slices.Compact(wf.BusinessSubflows)
	wf.Nodes, wf.BusinessExecutionNodes = steps, defs
	return wf, nil
}

func subflowEdge(src, dst, when string) domain.WorkflowEdge {
	return domain.WorkflowEdge{ID: src + "-" + dst, Source: src, Target: dst, When: when}
}

func validateChildMappings(node domain.BusinessNode, fields []domain.BusinessField) error {
	if len(node.Outputs) > 32 {
		return fmt.Errorf("节点「%s」最多可配置 32 个输出映射", node.Name)
	}
	allowed := map[string]bool{}
	for _, field := range fields {
		allowed[field.Key] = true
		if field.Required && node.Mapping[field.Key] == "" {
			return fmt.Errorf("节点「%s」需要映射必填输入「%s」", node.Name, field.Label)
		}
	}
	for key := range node.Mapping {
		if !allowed[key] {
			return fmt.Errorf("节点「%s」使用了子流程未定义的输入「%s」", node.Name, key)
		}
	}
	return nil
}

func scopedSubflowStep(parent *domain.WorkflowDefinition, child domain.WorkflowDefinition, call domain.BusinessNode, step domain.WorkflowNode, names map[string]string, entry string) (domain.WorkflowNode, error) {
	step.ID, step.Name = names[step.ID], call.Name+" / "+step.Name
	switch step.Type {
	case "script":
		cfg, _, ok := decodeBusinessNodeScript(step.Script)
		if !ok {
			return step, fmt.Errorf("节点「%s」引用的子流程脚本版本不兼容", call.Name)
		}
		cfg.Node.ID = step.ID
		cfg.Node.Mapping = remapReferences(cfg.Node.Mapping, names)
		cfg.Node.Field = remapReference(cfg.Node.Field, names)
		if cfg.InputScope == "" {
			cfg.InputScope = entry
		} else {
			cfg.InputScope = names[cfg.InputScope]
			if cfg.InputScope == "" {
				return step, fmt.Errorf("节点「%s」引用的子流程输入无效", call.Name)
			}
		}
		step.Script = businessNodeScript(cfg)
		step.ArtifactOutputs = []domain.ArtifactContract{{Name: step.ID + "-result", Path: "luma/" + step.ID + ".json",
			MediaType: "application/json", Required: true}}
	case "agent":
		if step.BusinessInputScope == "" {
			step.BusinessInputScope = entry
		} else {
			step.BusinessInputScope = names[step.BusinessInputScope]
		}
		if agent, ok := child.BusinessAgents[step.AgentID]; ok {
			if parent.BusinessAgents == nil {
				parent.BusinessAgents = map[string]domain.AgentDefinition{}
			}
			step.AgentID = subflowID(call.ID, step.AgentID)
			parent.BusinessAgents[step.AgentID] = agent
		}
	}
	return step, nil
}
