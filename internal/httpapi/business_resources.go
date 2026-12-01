package httpapi

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"agentflow/internal/business"
	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const workAgentPrefix = "luma-agent-"

func (h *businessWorkflowHandlers) workspaceConnections(projectID string) ([]business.Connection, error) {
	return h.resourceConnections(h.repo.BusinessWorkflowRepo, projectID)
}

func (h *businessWorkflowHandlers) resourceConnections(resources *repo.BusinessWorkflowRepo, projectID string) ([]business.Connection, error) {
	registered, err := resources.BusinessConnections(projectID)
	if err != nil {
		return nil, err
	}
	for i := range registered {
		registered[i].Secret = business.SecretReference(registered[i].Secret)
	}
	return append(business.VisibleConnections(h.connections, projectID), registered...), nil
}

func workAgentEditable(agent domain.AgentDefinition, projectID string) bool {
	return agent.ProjectID == projectID && !agent.Shared && strings.HasPrefix(agent.ID, workAgentPrefix)
}

func (h *businessWorkflowHandlers) resources(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	manageConnections := h.isPlatformAdmin(c.Request)
	states, err := h.repo.BusinessResourceStates(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	references, err := h.repo.BusinessResourceReferences(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	agents, connections := []gin.H{}, []gin.H{}
	for _, agent := range h.repo.Agents() {
		if agent.ProjectID != p.ID && !agent.Shared {
			continue
		}
		key := repo.BusinessResourceKey{Type: "agent", ID: agent.ID}
		state := states[key]
		if state == repo.BusinessResourceDeleted {
			continue
		}
		owned := workAgentEditable(agent, p.ID)
		view := resourceLifecycleView(state, owned, references[key])
		view["id"], view["name"], view["executorId"], view["model"], view["shared"] = agent.ID, agent.Name, agent.ExecutorID, agent.Model, agent.Shared
		if owned && state == "" {
			view["prompt"] = agent.Prompt
		}
		agents = append(agents, view)
	}
	available, err := h.workspaceConnections(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	for _, conn := range available {
		key := repo.BusinessResourceKey{Type: "connection", ID: conn.ID}
		state := states[key]
		if state == repo.BusinessResourceDeleted {
			continue
		}
		preset := conn.ProjectID == ""
		owned := manageConnections && !preset
		view := resourceLifecycleView(state, owned, references[key])
		view["id"], view["name"], view["kind"], view["preset"] = conn.ID, conn.Name, conn.Kind, preset
		if owned && state == "" {
			view["endpoint"], view["secretEnv"] = conn.Endpoint, conn.Secret
			view["statusEndpoint"] = conn.StatusEndpoint
			view["method"], view["operation"], view["model"] = conn.Method, conn.Operation, conn.Model
		}
		connections = append(connections, view)
	}
	availableShared, err := sharedResourceViews(h.repo.BusinessWorkflowRepo, p.ID, &agents, &connections)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, gin.H{"agents": agents, "connections": connections, "executors": workResourceExecutors(),
		"canManageConnections": manageConnections, "sharedAvailable": availableShared})
}

func resourceLifecycleView(state string, owned, referenced bool) gin.H {
	return gin.H{"voided": state == repo.BusinessResourceVoided, "editable": owned && state == "",
		"canVoid": state == "", "canDelete": owned && !referenced, "referenced": referenced}
}

func (h *businessWorkflowHandlers) changeResourceState(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	var req struct{ Type, ID, Action string }
	if !workBind(c, &req) {
		return
	}
	if (req.Type != "agent" && req.Type != "connection") || req.ID == "" || len(req.ID) > 128 ||
		(req.Action != "void" && req.Action != "delete") {
		workAbort(c, 400, "请选择资源和操作")
		return
	}
	admin := h.isPlatformAdmin(c.Request)
	key := repo.BusinessResourceKey{Type: req.Type, ID: req.ID}
	err := h.repo.WithBusinessResources(p.ID, func(resources *repo.BusinessWorkflowRepo) error {
		states, err := resources.BusinessResourceStates(p.ID)
		if err != nil {
			return err
		}
		canDelete := false
		switch req.Type {
		case "agent":
			agent, found := h.repo.Agent(req.ID)
			if !found || (agent.ProjectID != p.ID && !agent.Shared) {
				return gorm.ErrRecordNotFound
			}
			canDelete = workAgentEditable(agent, p.ID)
		case "connection":
			connections, err := h.resourceConnections(resources, p.ID)
			if err != nil {
				return err
			}
			index := slices.IndexFunc(connections, func(conn business.Connection) bool { return conn.ID == req.ID })
			if index < 0 {
				return gorm.ErrRecordNotFound
			}
			canDelete = admin && connections[index].ProjectID == p.ID
		}
		state := states[key]
		if req.Action == "delete" {
			if !canDelete {
				return errResourceDeletePermission
			}
			references, err := resources.BusinessResourceReferences(p.ID)
			if err != nil {
				return err
			}
			if references[key] {
				return fmt.Errorf("%w，该资源已被流程引用，只能作废", repo.ErrBusinessResource)
			}
			if state == repo.BusinessResourceDeleted {
				return nil
			}
			return resources.SetBusinessResourceState(p.ID, key, repo.BusinessResourceDeleted)
		}
		if state == repo.BusinessResourceDeleted {
			return gorm.ErrRecordNotFound
		}
		if state == repo.BusinessResourceVoided {
			return nil
		}
		return resources.SetBusinessResourceState(p.ID, key, repo.BusinessResourceVoided)
	})
	if errors.Is(err, errResourceDeletePermission) {
		workAbort(c, 403, "没有删除该资源的权限，可以在当前空间作废")
	} else if err != nil {
		workError(c, err)
	} else {
		c.JSON(200, gin.H{"ok": true})
	}
}

var errResourceDeletePermission = errors.New("cannot delete business resource")

func checkResourceEdit(resources *repo.BusinessWorkflowRepo, projectID string, key repo.BusinessResourceKey) error {
	states, err := resources.BusinessResourceStates(projectID)
	if err != nil {
		return err
	}
	if states[key] != "" {
		return fmt.Errorf("%w，请刷新资源列表", repo.ErrBusinessResource)
	}
	return nil
}

func (h *businessWorkflowHandlers) saveResourceAgent(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	var req struct{ ID, Name, ExecutorID, Model, Prompt string }
	if !workBind(c, &req) {
		return
	}
	req.Name, req.Model, req.Prompt = strings.TrimSpace(req.Name), strings.TrimSpace(req.Model), strings.TrimSpace(req.Prompt)
	req.ExecutorID = strings.TrimSpace(req.ExecutorID)
	if !workName(req.Name) || req.Prompt == "" || len([]rune(req.Prompt)) > 10000 || len(req.Model) > 160 {
		workAbort(c, 400, "请检查角色名称、模型和工作指令")
		return
	}
	agent := domain.AgentDefinition{ID: workAgentPrefix + uuid.NewString(), ProjectID: p.ID, Version: 1}
	if req.ID != "" {
		existing, found := h.repo.Agent(req.ID)
		if !found || !workAgentEditable(existing, p.ID) {
			workAbort(c, 404, "未找到可编辑的 Agent 角色")
			return
		}
		agent = existing
		agent.Version++
	}
	agent.Name, agent.ExecutorID, agent.Model, agent.Prompt = req.Name, req.ExecutorID, req.Model, req.Prompt
	if err := validateCatalogAgentExecutor(&agent); err != nil {
		workAbort(c, 400, err.Error())
		return
	}
	err := h.repo.WithBusinessResources(p.ID, func(resources *repo.BusinessWorkflowRepo) error {
		if err := checkResourceEdit(resources, p.ID, repo.BusinessResourceKey{Type: "agent", ID: agent.ID}); err != nil {
			return err
		}
		return h.repo.PutAgentWithSharing(agent)
	})
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, gin.H{"id": agent.ID, "name": agent.Name, "kind": "agent"})
}

func (h *businessWorkflowHandlers) saveResourceConnection(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	if !h.isPlatformAdmin(c.Request) {
		workAbort(c, 403, "只有平台管理员可以注册连接")
		return
	}
	var conn business.Connection
	if !workBind(c, &conn) {
		return
	}
	updating := conn.ID != ""
	if !updating {
		conn.ID = "conn_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	}
	conn.ProjectID, conn.Projects = p.ID, nil
	conn, err := business.ValidateConnection(conn, os.Getenv("LUMAFLOW_ALLOW_HTTP_CONNECTIONS") == "1")
	if err != nil {
		workAbort(c, 400, err.Error())
		return
	}
	err = h.repo.WithBusinessResources(p.ID, func(resources *repo.BusinessWorkflowRepo) error {
		if err := checkResourceEdit(resources, p.ID, repo.BusinessResourceKey{Type: "connection", ID: conn.ID}); err != nil {
			return err
		}
		return resources.SaveBusinessConnection(conn, updating)
	})
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, gin.H{"id": conn.ID, "name": conn.Name, "kind": conn.Kind})
}
