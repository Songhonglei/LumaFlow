package httpapi

import (
	"fmt"
	"strconv"
	"strings"

	"agentflow/internal/business"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *businessWorkflowHandlers) businessSubflowOptions(c *gin.Context, space domain.Project, excluded string) ([]gin.H, error) {
	out := []gin.H{}
	flows, err := h.repo.BusinessFlows(space.ID)
	if err != nil {
		return nil, err
	}
	allowed := h.flowAccess(c)
	eligible := map[string]domain.BusinessFlow{}
	for _, flow := range flows {
		if flow.ID != excluded && flow.Version > 0 && allowed(space, flow.BusinessFlow) {
			eligible[flow.ID] = flow.BusinessFlow
		}
	}
	releases, err := h.repo.BusinessReleaseOptions(space.ID)
	if err != nil {
		return nil, err
	}
	for _, release := range releases {
		if flow, ok := eligible[release.FlowID]; ok {
			out = append(out, gin.H{"id": release.ID, "name": fmt.Sprintf("%s · v%d", flow.Name, release.Number),
				"flowId": release.FlowID, "flowName": flow.Name, "version": release.Number, "active": release.Number == flow.Version})
		}
	}
	return out, nil
}

func (h *businessWorkflowHandlers) businessSubflowDetails(c *gin.Context) {
	space, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	release, err := h.repo.BusinessRelease(c.Param("releaseId"))
	if err != nil || release.ProjectID != space.ID || release.Number == 0 {
		workAbort(c, 404, "未找到可使用的子流程版本")
		return
	}
	flow, err := h.repo.BusinessFlow(release.FlowID)
	if err != nil || !h.flowAccess(c)(space, flow) {
		workAbort(c, 404, "未找到可使用的子流程版本")
		return
	}
	nodes := []gin.H{}
	for _, node := range release.Definition.Nodes {
		if node.Type != "approval" && node.Type != "agent" {
			nodes = append(nodes, gin.H{"id": node.ID, "name": node.Name, "type": node.Type, "results": business.BusinessResultTypes(node)})
		}
	}
	c.JSON(200, gin.H{"fields": release.Definition.Fields, "outputs": nodes})
}

func (h *businessWorkflowHandlers) exportBusinessTemplate(c *gin.Context) {
	flow, err := h.repo.BusinessFlow(c.Param("id"))
	if err != nil {
		workError(c, err)
		return
	}
	space, ok := h.space(c, flow.ProjectID, false)
	if !ok {
		return
	}
	if !h.flowAccess(c)(space, flow) {
		workAbort(c, 404, "未找到可导出的流程")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Disposition", "attachment; filename=lumaflow-template.json")
	c.JSON(200, business.ExportTemplate(flow))
}

func (h *businessWorkflowHandlers) importBusinessTemplate(c *gin.Context) {
	space, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	var input struct {
		Template business.Template
		Mappings map[string]string
		Preview  bool
	}
	if !workBind(c, &input) {
		return
	}
	draft, err := input.Template.Draft()
	if err != nil {
		workAbort(c, 400, err.Error())
		return
	}
	draft.ID = "bf-" + uuid.NewString()
	draft.ProjectID, draft.CreatedBy, draft.OwnerID = space.ID, workActor(c).ID, workActor(c).ID
	compiler, err := h.compiler(space, h.repo.BusinessWorkflowRepo, draft, h.flowAccess(c))
	if err != nil {
		workError(c, err)
		return
	}
	shared, err := h.repo.BusinessSharedResources()
	if err != nil {
		workError(c, err)
		return
	}
	states, err := h.repo.BusinessResourceStates(space.ID)
	if err != nil {
		workError(c, err)
		return
	}
	for _, resource := range shared {
		if !resource.Disabled && resource.Allows(space.ID) && states[sharedResourceKey(resource)] == repo.BusinessResourceEnabled {
			if compiler.Shared == nil {
				compiler.Shared = map[string]business.SharedResourceSnapshot{}
			}
			compiler.Shared[resource.ID] = business.SharedResourceSnapshot{Connection: resource.Connection}
		}
	}
	missing := []string{}
	for i := range draft.Nodes {
		node := &draft.Nodes[i]
		if !business.TemplateResource(node.Type) || (node.Type == "approval" && node.ApprovalSource != "") {
			continue
		}
		id := input.Mappings[node.ID]
		if id == "" {
			missing = append(missing, node.ID)
			continue
		}
		if !applyBusinessTemplateMapping(node, id, compiler, states) {
			workAbort(c, 400, fmt.Sprintf("节点「%s」需要选择目标空间内可用的资源", node.Name))
			return
		}
	}
	if input.Preview {
		c.JSON(200, gin.H{"draft": draft, "missing": missing})
		return
	}
	saved, err := h.repo.SaveBusinessFlow(draft, h.flowAccess(c))
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(201, gin.H{"draft": saved, "missing": missing})
}

func applyBusinessTemplateMapping(node *domain.BusinessNode, id string, c business.Catalog, states map[repo.BusinessResourceKey]string) bool {
	switch node.Type {
	case "approval":
		if node.ApprovalMode == "all" || node.ApprovalMode == "any" {
			seen := map[int64]bool{}
			for _, part := range strings.Split(id, ",") {
				uid, err := strconv.ParseInt(part, 10, 64)
				if err != nil || seen[uid] || !c.CanApprove(uid) {
					return false
				}
				seen[uid] = true
				node.Assignees = append(node.Assignees, uid)
			}
			return len(seen) >= 2 && len(seen) <= 20
		}
		userID, err := strconv.ParseInt(id, 10, 64)
		if err != nil || !c.CanApprove(userID) {
			return false
		}
		node.Assignee = userID
	case "subflow":
		if _, err := c.Subflow(id); err != nil {
			return false
		}
		node.Config = id
	case "agent":
		return false
	default:
		if c.Shared[id].Connection.Kind == node.Type {
			node.Config = id
			return true
		}
		if states[repo.BusinessResourceKey{Type: "connection", ID: id}] != "" {
			return false
		}
		for _, conn := range c.Connections {
			if conn.ID == id && conn.Kind == node.Type {
				node.Config = id
				return true
			}
		}
		return false
	}
	return true
}
