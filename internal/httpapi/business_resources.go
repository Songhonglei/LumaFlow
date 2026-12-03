package httpapi

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"

	"agentflow/internal/access"
	"agentflow/internal/business"
	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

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

func (h *businessWorkflowHandlers) resourceScope(c *gin.Context, space domain.Project) (string, bool) {
	id := c.Query("flowId")
	if id == "" {
		return "", true
	}
	flow, err := h.repo.BusinessFlow(id)
	if err != nil || flow.ProjectID != space.ID || !h.flowAccess(c)(space, flow) {
		workAbort(c, 403, "没有此流程的资源权限")
		return "", false
	}
	return id, true
}

func delegatedConnectionAllowed(conn business.Connection) bool {
	endpoint, err := url.Parse(conn.Endpoint)
	if err != nil || endpoint.Scheme != "https" || conn.Secret != "" {
		return false
	}
	for _, host := range strings.Split(os.Getenv("LUMAFLOW_DELEGATED_CONNECTION_HOSTS"), ",") {
		if strings.TrimSpace(host) != "" && strings.EqualFold(strings.TrimSpace(host), endpoint.Host) {
			return true
		}
	}
	return false
}

func scopedConnection(conn business.Connection, scope string) bool {
	return conn.BusinessFlowID == "" || conn.BusinessFlowID == scope
}

func (h *businessWorkflowHandlers) resources(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	scope, ok := h.resourceScope(c, p)
	if !ok {
		return
	}
	manageSpace := !p.BusinessFrozen && scope == "" && (h.isPlatformAdmin(c.Request) || access.ManagesSpace(workSpaceRole(p, workActor(c).ID)))
	manageResources := manageSpace || (!p.BusinessFrozen && scope != "")
	platform := h.isPlatformAdmin(c.Request)
	manageConnections := manageResources && (platform || strings.TrimSpace(os.Getenv("LUMAFLOW_DELEGATED_CONNECTION_HOSTS")) != "")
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
	connections := []gin.H{}
	available, err := h.workspaceConnections(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	for _, conn := range available {
		if !scopedConnection(conn, scope) {
			continue
		}
		key := repo.BusinessResourceKey{Type: "connection", ID: conn.ID}
		state := states[key]
		if state == repo.BusinessResourceDeleted {
			continue
		}
		preset := conn.ProjectID == ""
		owned := manageConnections && !preset && conn.BusinessFlowID == scope && (platform || delegatedConnectionAllowed(conn))
		view := resourceLifecycleView(state, owned, references[key])
		view["canVoid"] = state == "" && (manageSpace || owned)
		view["flowScoped"] = conn.BusinessFlowID != ""
		view["id"], view["name"], view["kind"], view["preset"] = conn.ID, conn.Name, conn.Kind, preset
		if owned && state == "" {
			view["endpoint"], view["secretEnv"] = conn.Endpoint, conn.Secret
			view["statusEndpoint"] = conn.StatusEndpoint
			view["method"], view["operation"], view["model"] = conn.Method, conn.Operation, conn.Model
		}
		connections = append(connections, view)
	}
	availableShared, err := sharedResourceViews(h.repo.BusinessWorkflowRepo, p.ID, &connections)
	if err != nil {
		workError(c, err)
		return
	}
	if !manageSpace {
		for _, resource := range connections {
			if resource["canVoid"] == true && resource["editable"] == true && resource["shared"] != true {
				continue
			}
			for _, key := range []string{"canVoid", "canDelete", "editable", "canEnable", "canDisable", "canConfigure"} {
				resource[key] = false
			}
			delete(resource, "defaults")
		}
		availableShared = nil
	}
	c.JSON(200, gin.H{"connections": connections,
		"canManageConnections": manageConnections, "sharedAvailable": availableShared})
}

func resourceLifecycleView(state string, owned, referenced bool) gin.H {
	return gin.H{"voided": state == repo.BusinessResourceVoided, "editable": owned && state == "",
		"canVoid": state == "", "canDelete": owned && !referenced, "referenced": referenced}
}

func (h *businessWorkflowHandlers) changeResourceState(c *gin.Context) {
	p, scope, ok := h.editableResourceScope(c)
	if !ok {
		return
	}
	var req struct{ Type, ID, Action string }
	if !workBind(c, &req) {
		return
	}
	if req.Type != "connection" || req.ID == "" || len(req.ID) > 128 ||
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
		case "connection":
			connections, err := h.resourceConnections(resources, p.ID)
			if err != nil {
				return err
			}
			index := slices.IndexFunc(connections, func(conn business.Connection) bool { return conn.ID == req.ID })
			if index < 0 || connections[index].BusinessFlowID != scope {
				return gorm.ErrRecordNotFound
			}
			conn := connections[index]
			canDelete = conn.ProjectID == p.ID && (admin || delegatedConnectionAllowed(conn))
			if scope != "" && !canDelete {
				return errResourceDeletePermission
			}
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

func (h *businessWorkflowHandlers) editableResourceScope(c *gin.Context) (domain.Project, string, bool) {
	if c.Query("flowId") == "" {
		p, ok := h.managedSpace(c, c.Param("id"))
		return p, "", ok
	}
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return p, "", false
	}
	scope, ok := h.resourceScope(c, p)
	return p, scope, ok
}

func (h *businessWorkflowHandlers) saveResourceConnection(c *gin.Context) {
	p, scope, ok := h.editableResourceScope(c)
	if !ok {
		return
	}
	platform := h.isPlatformAdmin(c.Request)
	var conn business.Connection
	if !workBind(c, &conn) {
		return
	}
	if !platform && !delegatedConnectionAllowed(conn) {
		workAbort(c, 403, "请选择平台允许的 HTTPS 主机。带部署凭证的连接由平台管理员注册")
		return
	}
	updating := conn.ID != ""
	if !updating {
		conn.ID = "conn_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	}
	conn.ProjectID, conn.BusinessFlowID, conn.Projects = p.ID, scope, nil
	conn, err := business.ValidateConnection(conn, os.Getenv("LUMAFLOW_ALLOW_HTTP_CONNECTIONS") == "1")
	if err != nil {
		workAbort(c, 400, err.Error())
		return
	}
	err = h.repo.WithBusinessResources(p.ID, func(resources *repo.BusinessWorkflowRepo) error {
		if updating {
			existing, err := resources.BusinessConnections(p.ID)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(existing, func(item business.Connection) bool {
				return item.ID == conn.ID && item.BusinessFlowID == scope && (platform || delegatedConnectionAllowed(item))
			}) {
				return gorm.ErrRecordNotFound
			}
		}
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
