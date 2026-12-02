package httpapi

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"agentflow/internal/business"
	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *businessWorkflowHandlers) platformResources(c *gin.Context) {
	if !h.isPlatformAdmin(c.Request) {
		workAbort(c, 403, "只有平台管理员可以管理共享资源")
		return
	}
	rows, err := h.repo.BusinessSharedResources()
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, gin.H{"items": rows, "executors": workResourceExecutors()})
}

func (h *businessWorkflowHandlers) savePlatformResource(c *gin.Context) {
	if !h.isPlatformAdmin(c.Request) {
		workAbort(c, 403, "只有平台管理员可以管理共享资源")
		return
	}
	var req domain.BusinessSharedResource
	if !workBind(c, &req) {
		return
	}
	if req.ID == "" {
		req.ID = repo.BusinessSharedPrefix + strings.ReplaceAll(uuid.NewString(), "-", "")
		req.Revision, req.Disabled = 0, false
	} else if !repo.IsBusinessSharedID(req.ID) || req.Revision < 1 {
		workAbort(c, 400, "请选择共享资源")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if !workName(req.Name) {
		workAbort(c, 400, "请填写资源名称")
		return
	}
	switch req.Scope {
	case "", "all":
		req.Scope, req.Projects = "all", nil
	case "selected":
		slices.Sort(req.Projects)
		req.Projects = slices.Compact(req.Projects)
		if len(req.Projects) == 0 {
			workAbort(c, 400, "至少选择一个空间")
			return
		}
		active := make(map[string]bool)
		for _, project := range h.repo.Projects() {
			active[project.ID] = true
		}
		for _, id := range req.Projects {
			if !active[id] {
				workAbort(c, 400, "请选择可用的空间")
				return
			}
		}
	default:
		workAbort(c, 400, "请选择资源的可用范围")
		return
	}
	if err := business.ValidateResourceParameters(req.Defaults); err != nil {
		workAbort(c, 400, err.Error())
		return
	}
	if req.Kind == "agent" {
		agent := domain.AgentDefinition{ID: req.ID, Name: req.Name, Version: req.Revision + 1,
			ExecutorID: strings.TrimSpace(req.Agent.ExecutorID), Model: strings.TrimSpace(req.Agent.Model),
			Prompt: strings.TrimSpace(req.Agent.Prompt)}
		if agent.Prompt == "" || len([]rune(agent.Prompt)) > 10000 || len(agent.Model) > 160 {
			workAbort(c, 400, "请检查模型和工作指令")
			return
		}
		if err := validateCatalogAgentExecutor(&agent); err != nil {
			workAbort(c, 400, err.Error())
			return
		}
		req.Agent, req.Connection = agent, domain.BusinessConnection{}
	} else {
		conn := req.Connection
		conn.ID, conn.Name, conn.Kind, conn.ProjectID, conn.Projects = req.ID, req.Name, req.Kind, "", nil
		normalized, err := business.ValidateConnection(conn, os.Getenv("LUMAFLOW_ALLOW_HTTP_CONNECTIONS") == "1")
		if err != nil {
			workAbort(c, 400, err.Error())
			return
		}
		req.Connection, req.Agent = normalized, domain.AgentDefinition{}
	}
	saved, err := h.repo.SaveBusinessSharedResource(req)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, saved)
}

func workResourceExecutors() []gin.H {
	items := []gin.H{}
	for _, executor := range repo.BuiltInExecutors() {
		items = append(items, gin.H{"id": executor.ID, "name": executor.Name})
	}
	return items
}

func sharedResourceType(kind string) string {
	if kind == "agent" {
		return "agent"
	}
	return "connection"
}

func sharedResourceKey(row domain.BusinessSharedResource) repo.BusinessResourceKey {
	return repo.BusinessResourceKey{Type: sharedResourceType(row.Kind), ID: row.ID}
}

func sharedResourceSettings(resources *repo.BusinessWorkflowRepo, projectID string) (map[string]domain.BusinessResourceState, error) {
	rows, err := resources.BusinessResourceSettings(projectID)
	if err != nil {
		return nil, err
	}
	settings := make(map[string]domain.BusinessResourceState)
	for _, row := range rows {
		if repo.IsBusinessSharedID(row.ResourceID) {
			settings[row.ResourceID] = row
		}
	}
	return settings, nil
}

func (h *businessWorkflowHandlers) changeSharedResource(c *gin.Context) {
	project, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	var req struct {
		ID        string
		Action    string
		Revision  int
		Overrides map[string]any
	}
	if !workBind(c, &req) {
		return
	}
	if !repo.IsBusinessSharedID(req.ID) || !slices.Contains([]string{"enable", "disable", "configure"}, req.Action) {
		workAbort(c, 400, "请选择共享资源和操作")
		return
	}
	err := h.repo.WithBusinessResources(project.ID, func(resources *repo.BusinessWorkflowRepo) error {
		row, err := resources.LockBusinessSharedResource(req.ID)
		if err != nil {
			return err
		}
		settings, err := sharedResourceSettings(resources, project.ID)
		if err != nil {
			return err
		}
		current := settings[row.ID]
		key := sharedResourceKey(row)
		if !row.Allows(project.ID) || row.Disabled {
			return fmt.Errorf("%w，当前空间没有使用该共享资源的权限", repo.ErrBusinessResource)
		}
		switch req.Action {
		case "enable":
			return resources.SetBusinessResourceState(project.ID, key, repo.BusinessResourceEnabled)
		case "disable":
			return resources.SetBusinessResourceState(project.ID, key, repo.BusinessResourceVoided)
		case "configure":
			if current.State != repo.BusinessResourceEnabled || req.Revision != row.Revision {
				return repo.ErrBusinessRevision
			}
			if err := business.ValidateResourceParameters(req.Overrides); err != nil {
				return fmt.Errorf("%w，%s", repo.ErrBusinessResource, err)
			}
			overrides := business.ResourceOverrides(row.Defaults, req.Overrides)
			if len(overrides) != len(req.Overrides) {
				return fmt.Errorf("%w，请使用平台已定义的参数及类型", repo.ErrBusinessResource)
			}
			return resources.SaveBusinessResourceOverrides(project.ID, key, overrides)
		}
		return nil
	})
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func sharedResourceViews(resources *repo.BusinessWorkflowRepo, projectID string, agents, connections *[]gin.H) ([]gin.H, error) {
	available := []gin.H{}
	rows, err := resources.BusinessSharedResources()
	if err != nil {
		return nil, err
	}
	settings, err := sharedResourceSettings(resources, projectID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		state := settings[row.ID]
		authorized := !row.Disabled && row.Allows(projectID)
		if state.State == "" {
			if authorized {
				available = append(available, gin.H{"id": row.ID, "name": row.Name, "kind": row.Kind})
			}
			continue
		}
		active := authorized && state.State == repo.BusinessResourceEnabled
		view := gin.H{"id": row.ID, "name": row.Name, "kind": row.Kind, "managed": true, "voided": !active,
			"restricted": !authorized, "canEnable": authorized && !active, "canDisable": active}
		if authorized {
			view["revision"], view["defaults"] = row.Revision, row.Defaults
			view["overrides"] = business.ResourceOverrides(row.Defaults, state.Overrides)
			view["model"], view["operation"], view["executorId"] = row.Connection.Model, row.Connection.Operation, row.Agent.ExecutorID
			if row.Kind == "agent" {
				view["model"] = row.Agent.Model
			}
		}
		if row.Kind == "agent" {
			*agents = append(*agents, view)
		} else {
			*connections = append(*connections, view)
		}
	}
	return available, nil
}

func sharedResourceSnapshots(resources *repo.BusinessWorkflowRepo, flow domain.BusinessFlow) (map[string]business.SharedResourceSnapshot, error) {
	rows, err := resources.BusinessSharedResourcesForFlow(flow)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	settings, err := sharedResourceSettings(resources, flow.ProjectID)
	if err != nil {
		return nil, err
	}
	snapshots := make(map[string]business.SharedResourceSnapshot)
	for _, row := range rows {
		state := settings[row.ID]
		if row.Disabled || !row.Allows(flow.ProjectID) || state.State != repo.BusinessResourceEnabled {
			continue
		}
		snapshot := business.SharedResourceSnapshot{Connection: row.Connection, Agent: row.Agent,
			Parameters: business.ResourceParameterSnapshot(row.Defaults, state.Overrides)}
		// Grant changes do not change the execution configuration.
		snapshot.Agent.Version = 0
		raw, err := json.Marshal(snapshot)
		if err != nil {
			return nil, err
		}
		snapshot.Pin = workHash(string(raw))
		snapshots[row.ID] = snapshot
	}
	return snapshots, nil
}

func (h *businessWorkflowHandlers) setPlatformResourceStatus(c *gin.Context) {
	if !h.isPlatformAdmin(c.Request) {
		workAbort(c, 403, "只有平台管理员可以管理共享资源")
		return
	}
	var req struct {
		ID       string
		Revision int
		Disabled bool
	}
	if !workBind(c, &req) {
		return
	}
	if err := h.repo.SetBusinessSharedResourceStatus(req.ID, req.Revision, req.Disabled); err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
