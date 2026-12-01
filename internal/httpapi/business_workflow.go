package httpapi

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"

	"agentflow/internal/auth"
	"agentflow/internal/business"
	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type businessWorkflowHandlers struct {
	*deps
	connections []business.Connection
	sandboxID   string
}

const workAPI = "/api/work/v1"

func registerBusinessWorkflow(g *gin.Engine, d *deps) *businessWorkflowHandlers {
	connections, err := business.LoadConnections(os.Getenv("LUMAFLOW_CONNECTIONS_FILE"), os.Getenv("LUMAFLOW_ALLOW_HTTP_CONNECTIONS") == "1")
	if err != nil {
		log.Printf("Luma Flow connections unavailable: %v", err)
	}
	sandboxID := strings.TrimSpace(os.Getenv("LUMAFLOW_SANDBOX_ID"))
	if sandboxID == "" {
		sandboxID = "generic-docker"
	}
	h := &businessWorkflowHandlers{deps: d, connections: connections, sandboxID: sandboxID}
	g.Use(h.protectManagement)
	group := g.Group(workAPI, h.authenticate)
	group.GET("/session", h.session)
	group.GET("/spaces", h.spaces)
	group.GET("/platform/resources", h.platformResources)
	group.POST("/platform/resources", h.savePlatformResource)
	group.POST("/platform/resources/status", h.setPlatformResourceStatus)
	group.POST("/spaces/:id/resources/shared", h.changeSharedResource)
	group.POST("/spaces", h.newSpace)
	group.GET("/spaces/:id/catalog", h.catalog)
	group.GET("/spaces/:id/resources", h.resources)
	group.GET("/spaces/:id/notifications", h.listRunNotifications)
	group.POST("/spaces/:id/notifications/:noticeId/read", h.readRunNotification)
	group.GET("/spaces/:id/schedules", h.listSchedules)
	group.POST("/spaces/:id/schedules", h.createSchedule)
	group.POST("/spaces/:id/schedules/:scheduleId/disable", h.changeScheduleStatus)
	group.POST("/spaces/:id/schedules/:scheduleId/enable", h.changeScheduleStatus)
	group.GET("/spaces/:id/webhooks", h.listWebhooks)
	group.POST("/spaces/:id/webhooks", h.createWebhook)
	group.GET("/spaces/:id/webhooks/:hookId", h.webhookDetails)
	group.POST("/spaces/:id/webhooks/:hookId/key", h.changeWebhookKey)
	group.POST("/spaces/:id/webhooks/:hookId/disable", h.disableWebhook)
	g.POST(workWebhookRoute, h.deliverWebhook)
	group.POST("/spaces/:id/resources/agents", h.saveResourceAgent)
	group.POST("/spaces/:id/resources/connections", h.saveResourceConnection)
	group.POST("/spaces/:id/resources/lifecycle", h.changeResourceState)
	group.PUT("/spaces/:id/member", h.addMember)
	group.GET("/flows", h.flows)
	group.POST("/flows", h.saveFlow)
	group.POST("/flows/:id/publish", h.publishFlow)
	group.POST("/flows/:id/test", h.testFlow)
	group.GET("/apps", h.apps)
	group.POST("/apps", h.saveApp)
	group.GET("/apps/:id/workflows", h.appWorkflows)
	group.GET("/runs", h.businessRuns)
	group.POST("/runs", h.startRun)
	group.GET("/runs/:id", h.businessRun)
	group.POST("/runs/:id/decision", h.decide)
	group.POST("/runs/:id/resubmit", h.resubmit)
	group.POST("/runs/:id/retry", h.retryBusinessRun)
	group.POST("/runs/:id/cancel", h.cancelBusinessRun)
	group.GET("/runs/:id/evidence/:artifact", h.evidence)
	group.GET("/runs/:id/documents/:field", h.downloadBusinessDocument)
	return h
}

func (h *businessWorkflowHandlers) protectManagement(c *gin.Context) {
	path := c.Request.URL.Path
	protected := (strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, workAPI+"/") &&
		!strings.HasPrefix(path, "/api/auth/") && path != "/api/health" &&
		!isBusinessTransportPath(path)) || path == "/mcp"
	if protected && !h.isPlatformAdmin(c.Request) {
		workAbort(c, 403, "请通过 Luma Flow 工作台访问流程和任务")
		return
	}
	c.Next()
}

// Runner and agent-tool endpoints enforce their own scoped credentials.
func isBusinessTransportPath(path string) bool {
	return strings.HasPrefix(path, "/api/runners/") || strings.HasPrefix(path, "/api/runner/")
}

func (h *businessWorkflowHandlers) authenticate(c *gin.Context) {
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 {
		workAbort(c, 401, "请先登录")
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		origin := c.GetHeader("Origin")
		_, token := bearerToken(c.Request)
		host, err := url.Parse(origin)
		if !(origin == "" && token) && (err != nil || host.Host == "" || !strings.EqualFold(host.Host, c.Request.Host) || (host.Scheme != "https" && host.Scheme != "http")) {
			workAbort(c, 403, "请从已登录的工作台提交操作")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, workRequestLimit(c))
	}
	c.Set("lumaActor", user)
	c.Next()
}

func workActor(c *gin.Context) *auth.User { return c.MustGet("lumaActor").(*auth.User) }

func workAbort(c *gin.Context, code int, message string) {
	c.AbortWithStatusJSON(code, gin.H{"error": message})
}

func workError(c *gin.Context, err error) {
	log.Printf("Luma Flow operation failed: %T", err)
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		workAbort(c, 404, "未找到记录")
	case errors.Is(err, repo.ErrBusinessWebhookDisabled):
		workAbort(c, 410, err.Error())
	case errors.Is(err, repo.ErrBusinessWebhookKey):
		workAbort(c, 401, err.Error())
	case errors.Is(err, repo.ErrBusinessRevision), errors.Is(err, repo.ErrBusinessResource):
		workAbort(c, 409, err.Error())
	default:
		workAbort(c, 500, "操作未完成，请重试")
	}
}

func workRequestLimit(c *gin.Context) int64 {
	if c.GetHeader(business.DocumentRequestHeader) == "1" {
		switch c.FullPath() {
		case workWebhookRoute, workAPI + "/runs", workAPI + "/flows/:id/test", workAPI + "/runs/:id/resubmit":
			return business.DocumentRequestLimit
		}
	}
	return business.RequestLimit
}

func workRequestTooLarge(c *gin.Context) {
	message := "请求不能超过 180 KiB，请缩小附件"
	if workRequestLimit(c) == business.DocumentRequestLimit {
		message = "请求不能超过 8 MiB，请缩小附件"
	}
	workAbort(c, http.StatusRequestEntityTooLarge, message)
}

func workBind(c *gin.Context, data any) bool {
	if err := c.ShouldBindJSON(data); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			workRequestTooLarge(c)
		} else {
			workAbort(c, http.StatusBadRequest, "请检查提交内容和文件大小")
		}
		return false
	}
	return true
}

func (h *businessWorkflowHandlers) session(c *gin.Context) {
	u := workActor(c)
	c.JSON(200, gin.H{"id": u.ID, "name": u.LoginName, "platformAdmin": h.isPlatformAdmin(c.Request)})
}

func (h *businessWorkflowHandlers) space(c *gin.Context, id string, design bool) (domain.Project, bool) {
	p, found := h.repo.Project(id)
	u := workActor(c)
	canDesign := domain.CanReviewProjectJoin(p, u.ID) || h.isPlatformAdmin(c.Request)
	member := canDesign || domain.ProjectMemberRole(p, u.ID) != ""
	if !found || p.ArchivedAt != nil || !member || (design && !canDesign) {
		workAbort(c, 403, "没有该工作空间的操作权限")
		return domain.Project{}, false
	}
	return p, true
}

func (h *businessWorkflowHandlers) spaces(c *gin.Context) {
	u := workActor(c)
	admin := h.isPlatformAdmin(c.Request)
	out := []gin.H{}
	for _, p := range h.repo.Projects() {
		design := admin || domain.CanReviewProjectJoin(p, u.ID)
		if design || domain.ProjectMemberRole(p, u.ID) != "" {
			out = append(out, gin.H{"id": p.ID, "name": p.Name, "design": design})
		}
	}
	c.JSON(200, out)
}

func (h *businessWorkflowHandlers) newSpace(c *gin.Context) {
	var req struct{ Name string }
	if !workBind(c, &req) {
		return
	}
	if !workName(req.Name) {
		workAbort(c, 400, "请填写工作空间名称")
		return
	}
	id := "luma-" + uuid.NewString()
	p := domain.Project{ID: id, Key: "L" + id[5:13], Name: strings.TrimSpace(req.Name), OwnerID: workActor(c).ID}
	if err := h.repo.PutProject(p); err != nil {
		workError(c, err)
		return
	}
	c.JSON(201, gin.H{"id": p.ID, "name": p.Name, "design": true})
}

func workName(name string) bool {
	return strings.TrimSpace(name) != "" && len([]rune(name)) <= 100
}

func (h *businessWorkflowHandlers) addMember(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	var req struct{ Login, Role string }
	if !workBind(c, &req) {
		return
	}
	u, found := h.repo.UserByLoginName(strings.TrimSpace(req.Login))
	role, valid := domain.NormalizeProjectMemberRole(req.Role)
	if !found || !valid || u.ID == p.OwnerID {
		workAbort(c, 400, "请填写已注册的成员账号并选择权限")
		return
	}
	if !h.isPlatformAdmin(c.Request) && p.OwnerID != workActor(c).ID {
		workAbort(c, 403, "只有空间负责人可以配置成员")
		return
	}
	p.Members = slices.DeleteFunc(p.Members, func(member domain.ProjectMember) bool { return member.UserID == u.ID })
	p.Members = append(p.Members, domain.ProjectMember{UserID: u.ID, Role: role})
	if err := h.repo.PutProject(p); err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, gin.H{"id": u.ID, "name": u.LoginName, "role": role})
}

func (h *businessWorkflowHandlers) catalog(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	states, err := h.repo.BusinessResourceStates(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	users, workspaceMembers, agents, connections := []gin.H{}, []gin.H{}, []gin.H{}, []gin.H{}
	for _, u := range h.repo.Users() {
		role := domain.ProjectMemberRole(p, u.ID)
		if u.ID == p.OwnerID {
			role = "owner"
		}
		if role != "" {
			workspaceMembers = append(workspaceMembers, gin.H{"id": u.ID, "name": u.LoginName, "role": role})
		}
		if p.HasWritableMember(u.ID) {
			users = append(users, gin.H{"id": u.ID, "name": u.LoginName})
		}
	}
	for _, agent := range h.repo.Agents() {
		if (agent.ProjectID == p.ID || agent.Shared) && states[repo.BusinessResourceKey{Type: "agent", ID: agent.ID}] == "" {
			agents = append(agents, gin.H{"id": agent.ID, "name": agent.Name})
		}
	}
	available, err := h.workspaceConnections(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	for _, conn := range available {
		if states[repo.BusinessResourceKey{Type: "connection", ID: conn.ID}] == "" {
			connections = append(connections, gin.H{"id": conn.ID, "name": conn.Name, "kind": conn.Kind})
		}
	}
	shared, err := h.repo.BusinessSharedResources()
	if err != nil {
		workError(c, err)
		return
	}
	for _, row := range shared {
		if row.Disabled || !row.Allows(p.ID) || states[sharedResourceKey(row)] != repo.BusinessResourceEnabled {
			continue
		}
		if row.Kind == "agent" {
			agents = append(agents, gin.H{"id": row.ID, "name": row.Name})
		} else {
			connections = append(connections, gin.H{"id": row.ID, "name": row.Name, "kind": row.Kind})
		}
	}
	c.JSON(200, gin.H{"members": users, "workspaceMembers": workspaceMembers, "agents": agents, "connections": connections, "canManageMembers": p.OwnerID == workActor(c).ID || h.isPlatformAdmin(c.Request)})
}

func (h *businessWorkflowHandlers) flows(c *gin.Context) {
	p, ok := h.space(c, c.Query("projectId"), true)
	if !ok {
		return
	}
	flows, err := h.repo.BusinessFlows(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, flows)
}

func (h *businessWorkflowHandlers) saveFlow(c *gin.Context) {
	var flow domain.BusinessFlow
	if !workBind(c, &flow) {
		return
	}
	if _, ok := h.space(c, flow.ProjectID, true); !ok {
		return
	}
	if flow.ID == "" {
		flow.ID, flow.Revision, flow.Version = "bf-"+uuid.NewString(), 0, 0
	} else {
		prev, err := h.repo.BusinessFlow(flow.ID)
		if err != nil || prev.ProjectID != flow.ProjectID {
			workAbort(c, 404, "未找到流程")
			return
		}
	}
	flow.Name = strings.TrimSpace(flow.Name)
	if err := business.ValidateDraft(flow); err != nil {
		workAbort(c, 400, err.Error())
		return
	}
	saved, err := h.repo.SaveBusinessFlow(flow)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, saved)
}

func (h *businessWorkflowHandlers) compiler(p domain.Project, resources *repo.BusinessWorkflowRepo, flow domain.BusinessFlow) (business.Catalog, error) {
	connections, err := h.resourceConnections(resources, p.ID)
	if err != nil {
		return business.Catalog{}, err
	}
	shared, err := sharedResourceSnapshots(resources, flow)
	if err != nil {
		return business.Catalog{}, err
	}
	return business.Catalog{Connections: connections, SandboxID: h.sandboxID, Shared: shared,
		CanApprove: p.HasWritableMember,
		CanRunAgent: func(id string) bool {
			asset, ok := h.repo.Agent(id)
			return ok && (asset.ProjectID == p.ID || asset.Shared)
		},
	}, nil
}

func (h *businessWorkflowHandlers) publishFlow(c *gin.Context) {
	flow, err := h.repo.BusinessFlow(c.Param("id"))
	if err != nil {
		workError(c, err)
		return
	}
	p, ok := h.space(c, flow.ProjectID, true)
	if !ok {
		return
	}
	var req struct{ Revision int }
	if !workBind(c, &req) {
		return
	}
	var invalid error
	release, err := h.repo.PublishBusinessFlow(p.ID, flow.ID, req.Revision, func(resources *repo.BusinessWorkflowRepo, flow domain.BusinessFlow) (domain.WorkflowDefinition, error) {
		compiler, err := h.compiler(p, resources, flow)
		if err != nil {
			return domain.WorkflowDefinition{}, err
		}
		wf, err := compiler.Compile(flow)
		invalid = err
		return wf, err
	})
	if invalid != nil {
		workAbort(c, 400, invalid.Error())
		return
	}
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, release)
}

func (h *businessWorkflowHandlers) apps(c *gin.Context) {
	p, ok := h.space(c, c.Query("projectId"), false)
	if !ok {
		return
	}
	apps, err := h.repo.BusinessApps(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, apps)
}

func (h *businessWorkflowHandlers) saveApp(c *gin.Context) {
	var app domain.BusinessApp
	if !workBind(c, &app) {
		return
	}
	if _, ok := h.space(c, app.ProjectID, true); !ok {
		return
	}
	if !workName(app.Name) || len([]rune(app.Description)) > 200 || len(app.Flows) > 32 {
		workAbort(c, 400, "请检查工作台名称、说明和流程数量")
		return
	}
	if app.ID == "" {
		app.ID = "ba-" + uuid.NewString()
	} else {
		prev, err := h.repo.BusinessApp(app.ID)
		if err != nil || prev.ProjectID != app.ProjectID {
			workAbort(c, 404, "未找到工作台")
			return
		}
	}
	availableColumns := map[string]bool{"version": true, "updatedAt": true, "app": true}
	for _, id := range app.Flows {
		flow, err := h.repo.BusinessFlow(id)
		if err != nil || flow.ProjectID != app.ProjectID || flow.Version == 0 {
			workAbort(c, 400, "只能选择工作空间内已发布的流程")
			return
		}
		release, err := h.repo.BusinessRelease(workReleaseID(id, flow.Version))
		if err != nil {
			workError(c, err)
			return
		}
		for _, field := range release.Definition.Fields {
			if field.Type != "attachment" {
				availableColumns["field:"+field.Key] = true
			}
		}
	}
	app.Columns = cleanWorkColumns(app.Columns, availableColumns)
	saved, err := h.repo.SaveBusinessApp(app)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, saved)
}

func cleanWorkColumns(cols []string, allowed map[string]bool) []string {
	out := []string{}
	for _, key := range cols {
		if allowed[key] && !slices.Contains(out, key) && len(out) < 8 {
			out = append(out, key)
		}
	}
	return out
}

func (h *businessWorkflowHandlers) appWorkflows(c *gin.Context) {
	app, err := h.repo.BusinessApp(c.Param("id"))
	if err != nil {
		workError(c, err)
		return
	}
	if _, ok := h.space(c, app.ProjectID, false); !ok {
		return
	}
	out := []gin.H{}
	for _, id := range app.Flows {
		flow, err := h.repo.BusinessFlow(id)
		if err != nil || flow.ProjectID != app.ProjectID || flow.Version == 0 {
			continue
		}
		release, err := h.repo.BusinessRelease(workReleaseID(id, flow.Version))
		if err != nil {
			continue
		}
		out = append(out, gin.H{"id": release.ID, "name": release.Definition.Name, "version": release.Number, "fields": release.Definition.Fields})
	}
	c.JSON(200, gin.H{"app": app, "workflows": out})
}
