package httpapi

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"

	"agentflow/internal/access"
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
	connections      []business.Connection
	sandboxID        string
	outboundHandlers *businessOutboundHandlers
	monitorHandlers  *businessMonitorHandlers
	agentHandlers    *businessAgentHandlers
}

const workAPI = "/api/work/v1"

func registerBusinessWorkflow(g *gin.Engine, d *deps, settings *platformSettingsHandlers) *businessWorkflowHandlers {
	connections, err := business.LoadConnections(os.Getenv("LUMAFLOW_CONNECTIONS_FILE"), os.Getenv("LUMAFLOW_ALLOW_HTTP_CONNECTIONS") == "1")
	if err != nil {
		log.Printf("Luma Flow connections unavailable: %v", err)
	}
	sandboxID := strings.TrimSpace(os.Getenv("LUMAFLOW_SANDBOX_ID"))
	if sandboxID == "" {
		sandboxID = "generic-docker"
	}
	h := &businessWorkflowHandlers{deps: d, connections: connections, sandboxID: sandboxID}
	h.outboundHandlers = &businessOutboundHandlers{deps: d, workflow: h}
	h.monitorHandlers = &businessMonitorHandlers{deps: d, workflow: h}
	h.agentHandlers = &businessAgentHandlers{deps: d}
	g.Use(h.protectManagement)
	group := g.Group(workAPI, h.authenticate)
	group.GET("/session", h.profile)
	group.GET("/profile", h.profile)
	group.GET("/agent", h.agentHandlers.agentIdentity)
	tokens := &tokenHandlers{deps: d}
	group.GET("/agent-tokens", tokens.authTokens)
	group.POST("/agent-tokens", h.agentHandlers.createAgentToken(tokens))
	group.DELETE("/agent-tokens/:id", tokens.authToken)

	group.PUT("/profile", h.saveProfile)
	group.POST("/profile/password", h.changeOwnPassword)
	group.GET("/platform/users", h.platformUsers)
	group.POST("/platform/users", h.createPlatformUser)
	group.POST("/platform/users/:id/:action", h.changePlatformUser)
	group.GET("/platform/spaces", h.platformSpaces)
	group.GET("/platform/audit", h.audit)
	publicURL := func(c *gin.Context) {
		if workInteractive(c) {
			settings.publicURL(c)
		}
	}
	group.GET("/platform/public-url", publicURL)
	group.PUT("/platform/public-url", publicURL)
	for _, prefix := range []string{"/platform/monitor", "/spaces/:id/monitor"} {
		group.GET(prefix, h.monitorHandlers.alerts)
		group.GET(prefix+"/alerts/:alertId", h.monitorHandlers.alert)
		group.POST(prefix+"/alerts/:alertId", h.monitorHandlers.alert)
		group.GET(prefix+"/rules", h.monitorHandlers.rules)
		group.PUT(prefix+"/rules", h.monitorHandlers.rules)
	}
	group.POST("/platform/monitor/rules", h.monitorHandlers.rules)
	group.POST("/platform/monitor/rules/status", h.monitorHandlers.ruleStatus)
	group.POST("/platform/monitor/rules/check", h.monitorHandlers.rules)
	group.DELETE("/platform/monitor/rules", h.monitorHandlers.ruleStatus)
	group.GET("/spaces/:id/members", h.members)
	group.GET("/spaces/:id/member-candidates", h.memberCandidates)
	group.GET("/spaces/joinable", h.joinableSpaces)
	group.POST("/spaces/:id/join", h.joinSpace)
	group.PUT("/spaces/:id/settings", h.saveSpaceSettings)
	group.GET("/flows/:id/admins", h.flowAdmins)
	group.PUT("/flows/:id/admins", h.saveFlowAdmins)
	group.GET("/spaces/:id/members/:memberId/dependencies", h.memberDependencies)
	group.GET("/platform/users/:id/dependencies", h.platformUserDependencies)
	group.GET("/spaces/:id/audit", h.audit)
	group.GET("/spaces/:id/approvals", h.spaceApprovals)
	group.GET("/spaces/:id/inbox", h.workInbox)
	group.GET("/spaces/:id/recent-flows", h.recentWorkFlows)
	group.POST("/runs/:id/assignment", h.reassignApproval)
	group.POST("/spaces/:id/state/:action", h.changeSpaceState)
	group.POST("/spaces/:id/owner", h.changeSpaceOwner)
	group.DELETE("/spaces/:id/members/:memberId", h.removeSpaceMember)
	group.POST("/flows/:id/owner", h.changeFlowOwner)
	group.GET("/spaces", h.spaces)
	group.GET("/platform/resources", h.platformResources)
	group.POST("/platform/resources", h.savePlatformResource)
	group.POST("/platform/resources/status", h.setPlatformResourceStatus)
	group.POST("/spaces/:id/resources/shared", h.changeSharedResource)
	group.POST("/spaces", h.newSpace)
	group.GET("/spaces/:id/catalog", h.catalog)
	group.GET("/spaces/:id/resources", h.resources)
	group.GET("/platform/notification-channels", h.outboundHandlers.channels)
	group.POST("/platform/notification-channels", h.outboundHandlers.channels)
	group.POST("/platform/notification-channels/check", h.outboundHandlers.channels)
	group.DELETE("/platform/notification-channels/:channelId", h.outboundHandlers.channelStatus)
	group.POST("/platform/notification-channels/:channelId/test", h.outboundHandlers.testChannel)
	group.POST("/platform/notification-channels/:channelId/status", h.outboundHandlers.channelStatus)
	group.GET("/spaces/:id/notification-channels", h.outboundHandlers.channels)
	group.GET("/spaces/:id/outbound", h.outboundHandlers.outbound)
	group.POST("/spaces/:id/outbound", h.outboundHandlers.outbound)
	group.POST("/spaces/:id/outbound/check", h.outboundHandlers.outbound)
	group.DELETE("/spaces/:id/outbound/:subscriptionId", h.outboundHandlers.outbound)
	group.PUT("/spaces/:id/outbound/:subscriptionId", h.outboundHandlers.outbound)
	group.GET("/spaces/:id/outbound/deliveries", h.outboundHandlers.outboundDeliveries)
	group.GET("/spaces/:id/outbound/:subscriptionId/:action", h.outboundHandlers.outboundAction)
	group.POST("/spaces/:id/outbound/:subscriptionId/:action", h.outboundHandlers.outboundAction)
	group.GET("/spaces/:id/notifications", h.listRunNotifications)
	group.POST("/spaces/:id/notifications/:noticeId/read", h.readRunNotification)
	group.POST("/spaces/:id/notifications/read-all", h.readAllRunNotifications)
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
	group.POST("/spaces/:id/resources/connections", h.saveResourceConnection)
	group.POST("/spaces/:id/resources/lifecycle", h.changeResourceState)
	group.PUT("/spaces/:id/member", h.addMember)
	group.GET("/flows", h.flows)
	group.GET("/flows/:id/template", h.exportBusinessTemplate)
	group.GET("/spaces/:id/subflows/:releaseId", h.businessSubflowDetails)
	group.POST("/spaces/:id/templates", h.importBusinessTemplate)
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
	group.POST("/runs/:id/remind", h.remindApproval)
	group.POST("/spaces/:id/decisions", h.batchDecide)
	group.GET("/spaces/:id/delegation", h.myDelegation)
	group.PUT("/spaces/:id/delegation", h.myDelegation)
	group.DELETE("/spaces/:id/delegation", h.myDelegation)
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
	if protected && (!isWorkStudioAssetPath(path, c.Request.Method) || !h.isPlatformAdmin(c.Request)) {
		workAbort(c, 403, "请通过 Luma Flow 工作台访问流程和任务")
		return
	}
	c.Next()
}

// The legacy catalog remains available to platform operators. Raw runtime
// endpoints cannot return business task inputs, artifacts, or approval data.
func isWorkStudioAssetPath(path, method string) bool {
	if (path == "/api/projects" || path == "/api/health") && method == http.MethodGet {
		return true
	}
	if path == "/api/platform/public-url" {
		return method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete
	}
	for _, prefix := range []string{"/api/agents", "/api/skills", "/api/rules", "/api/mcp-servers", "/api/executors", "/api/sandboxes"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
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
	if !h.agentHandlers.checkAgentCredential(c) {
		return
	}
	c.Next()
}

func workActor(c *gin.Context) *auth.User { return c.MustGet("lumaActor").(*auth.User) }

func workAbort(c *gin.Context, code int, message string) {
	c.AbortWithStatusJSON(code, gin.H{"error": message})
}

func workDuplicateCheck(c *gin.Context, duplicate bool, reason error) {
	message := ""
	if duplicate {
		message = reason.Error()
	}
	c.JSON(200, gin.H{"duplicate": duplicate, "message": message})
}

func workError(c *gin.Context, err error) {
	var subscriptionConflict repo.BusinessSubscriptionConflict
	log.Printf("Luma Flow operation failed: %T", err)
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		workAbort(c, 404, "未找到记录")
	case errors.Is(err, repo.ErrBusinessWebhookDisabled):
		workAbort(c, 410, err.Error())
	case errors.Is(err, repo.ErrBusinessWebhookKey):
		workAbort(c, 401, err.Error())
	case errors.As(err, &subscriptionConflict):
		c.AbortWithStatusJSON(409, gin.H{"error": subscriptionConflict.Error(), "conflicts": subscriptionConflict.Messages()})
	case errors.Is(err, repo.ErrBusinessRevision), errors.Is(err, repo.ErrBusinessResource),
		errors.Is(err, repo.ErrBusinessRequestConflict),
		errors.Is(err, repo.ErrBusinessRuleDuplicate), errors.Is(err, repo.ErrBusinessDeleteEnabled),
		errors.Is(err, repo.ErrBusinessChannelDuplicate), errors.Is(err, repo.ErrBusinessSubscriptionDuplicate):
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

func (h *businessWorkflowHandlers) space(c *gin.Context, id string, design bool) (domain.Project, bool) {
	if !checkAgentSpace(c, id) {
		return domain.Project{}, false
	}
	p, found := h.repo.Project(id)
	role := workSpaceRole(p, workActor(c).ID)
	if !found || p.ArchivedAt != nil || (!h.isPlatformAdmin(c.Request) && (role == "" || (design && !workDesign(role)))) {
		workAbort(c, 403, "没有该工作空间的操作权限")
		return domain.Project{}, false
	}
	if p.BusinessFrozen && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		workAbort(c, 409, "空间已冻结，请恢复后操作")
		return domain.Project{}, false
	}
	return p, true
}

func (h *businessWorkflowHandlers) canCreateSpace(c *gin.Context) bool {
	return h.isPlatformAdmin(c.Request) || os.Getenv("LUMAFLOW_ALLOW_MEMBER_SPACE_CREATION") == "1"
}

func (h *businessWorkflowHandlers) spaces(c *gin.Context) {
	u := workActor(c)
	platform := h.isPlatformAdmin(c.Request)
	out := []gin.H{}
	for _, p := range h.repo.Projects() {
		if token, ok := workAgentCredential(c); ok && p.ID != token.WorkSpaceID {
			continue
		}
		if role := workSpaceRole(p, u.ID); role != "" || platform {
			out = append(out, workSpaceView(p, role, platform))
		}
	}
	c.JSON(200, out)
}

func (h *businessWorkflowHandlers) newSpace(c *gin.Context) {
	if !h.canCreateSpace(c) {
		workAbort(c, 403, "请联系平台管理员创建工作空间")
		return
	}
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
	if err := h.repo.CreateBusinessSpace(p); err != nil {
		workError(c, err)
		return
	}
	c.JSON(201, gin.H{"id": p.ID, "name": p.Name, "design": true, "role": access.RoleOwner, "manage": true, "state": "active"})
}

func workName(name string) bool {
	return strings.TrimSpace(name) != "" && len([]rune(name)) <= 100
}

func (h *businessWorkflowHandlers) addMember(c *gin.Context) {
	if _, ok := h.managedSpace(c, c.Param("id")); !ok {
		return
	}
	var req struct{ Login, Role string }
	if !workBind(c, &req) {
		return
	}
	u, found := h.repo.UserByLoginName(strings.TrimSpace(req.Login))
	role, valid := domain.NormalizeProjectMemberRole(req.Role)
	if !found || !valid || !h.repo.BusinessAccountEnabled(u.ID) {
		workAbort(c, 400, "请填写正常使用的成员账号并选择权限")
		return
	}
	h.changeSpaceMember(c, u.ID, role)
}

func (h *businessWorkflowHandlers) members(c *gin.Context) {
	p, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	ids := []int64{p.OwnerID}
	for _, member := range p.Members {
		ids = append(ids, member.UserID)
	}
	profiles, err := h.repo.BusinessProfiles(ids)
	if err != nil {
		workError(c, err)
		return
	}
	out := []gin.H{}
	for _, u := range h.repo.Users() {
		if role := workSpaceRole(p, u.ID); role != "" {
			profile := profileView(u.ID, u.LoginName, profiles[u.ID])
			profile["role"] = role
			out = append(out, profile)
		}
	}
	c.JSON(200, out)
}

func (h *businessWorkflowHandlers) catalog(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	scope, ok := h.resourceScope(c, p)
	if !ok {
		return
	}
	states, err := h.repo.BusinessResourceStates(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	users, workspaceMembers, connections := []gin.H{}, []gin.H{}, []gin.H{}
	ids := []int64{p.OwnerID}
	for _, member := range p.Members {
		ids = append(ids, member.UserID)
	}
	profiles, err := h.repo.BusinessProfiles(ids)
	if err != nil {
		workError(c, err)
		return
	}
	for _, u := range h.repo.Users() {
		role := workSpaceRole(p, u.ID)
		if role != "" {
			workspaceMembers = append(workspaceMembers, gin.H{"id": u.ID, "name": u.LoginName, "role": role})
		}
		if access.WritableMember(role) && !profiles[u.ID].Disabled {
			users = append(users, gin.H{"id": u.ID, "name": u.LoginName})
		}
	}
	available, err := h.workspaceConnections(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	for _, conn := range available {
		if scopedConnection(conn, scope) && states[repo.BusinessResourceKey{Type: "connection", ID: conn.ID}] == "" {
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
		connections = append(connections, gin.H{"id": row.ID, "name": row.Name, "kind": row.Kind})
	}
	subflows, err := h.businessSubflowOptions(c, p, scope)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, gin.H{"members": users, "workspaceMembers": workspaceMembers, "connections": connections, "subflows": subflows, "canManageMembers": h.isPlatformAdmin(c.Request) || access.ManagesSpace(workSpaceRole(p, workActor(c).ID))})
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
	allowed := h.flowAccess(c)
	flows = slices.DeleteFunc(flows, func(flow repo.BusinessFlowOverview) bool {
		return !allowed(p, flow.BusinessFlow)
	})
	if c.Query("publishedFields") != "true" {
		c.JSON(200, flows)
		return
	}
	type publishedOverview struct {
		repo.BusinessFlowOverview
		PublishedFields []domain.BusinessField `json:"publishedFields"`
		PublishedName   string                 `json:"publishedName,omitempty"`
	}
	items := make([]publishedOverview, 0, len(flows))
	for _, flow := range flows {
		item := publishedOverview{BusinessFlowOverview: flow}
		if flow.Version > 0 {
			release, err := h.repo.BusinessRelease(workReleaseID(flow.ID, flow.Version))
			if err != nil {
				workError(c, err)
				return
			}
			item.PublishedFields = release.Definition.Fields
			item.PublishedName = release.Definition.Name
		}
		items = append(items, item)
	}
	c.JSON(200, items)
}

func (h *businessWorkflowHandlers) saveFlow(c *gin.Context) {
	var flow domain.BusinessFlow
	if !workBind(c, &flow) {
		return
	}
	space, ok := h.space(c, flow.ProjectID, true)
	if !ok {
		return
	}
	if flow.ID == "" {
		flow.ID, flow.Revision, flow.Version = "bf-"+uuid.NewString(), 0, 0
		flow.CreatedBy = workActor(c).ID
		flow.OwnerID, flow.AdminIDs = flow.CreatedBy, nil
	} else {
		prev, err := h.repo.BusinessFlow(flow.ID)
		if err != nil || prev.ProjectID != flow.ProjectID || !h.flowAccess(c)(space, prev) {
			workAbort(c, 404, "未找到可编辑的流程")
			return
		}
	}
	flow.Name = strings.TrimSpace(flow.Name)
	if err := business.ValidateDraft(flow); err != nil {
		workAbort(c, 400, err.Error())
		return
	}
	saved, err := h.repo.SaveBusinessFlow(flow, h.flowAccess(c))
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, saved)
}

func (h *businessWorkflowHandlers) compiler(p domain.Project, resources *repo.BusinessWorkflowRepo, flow domain.BusinessFlow, allowed func(domain.Project, domain.BusinessFlow) bool) (business.Catalog, error) {
	connections, err := h.resourceConnections(resources, p.ID)
	if err != nil {
		return business.Catalog{}, err
	}
	connections = slices.DeleteFunc(connections, func(conn business.Connection) bool { return !scopedConnection(conn, flow.ID) })
	shared, err := sharedResourceSnapshots(resources, flow)
	if err != nil {
		return business.Catalog{}, err
	}
	return business.Catalog{Connections: connections, SandboxID: h.sandboxID, Shared: shared,
		CanApprove: func(id int64) bool { return p.HasWritableMember(id) && resources.BusinessApproverEnabled(id) },
		Subflow: func(id string) (domain.BusinessRelease, error) {
			release, err := resources.BusinessRelease(id)
			if err != nil || release.ProjectID != p.ID || release.Number == 0 {
				return domain.BusinessRelease{}, gorm.ErrRecordNotFound
			}
			child, err := resources.BusinessFlow(release.FlowID)
			if err != nil || !allowed(p, child) {
				return domain.BusinessRelease{}, gorm.ErrRecordNotFound
			}
			if err := resources.CheckBusinessResources(release.ExecutionDefinition(), false); err != nil {
				return domain.BusinessRelease{}, err
			}
			return release, nil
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
	if !h.flowAccess(c)(p, flow) {
		workAbort(c, 403, "没有此流程的发布权限")
		return
	}
	var req struct{ Revision int }
	if !workBind(c, &req) {
		return
	}
	var invalid error
	allowed := h.flowAccess(c)
	release, err := h.repo.PublishBusinessFlow(p.ID, flow.ID, req.Revision, allowed, func(resources *repo.BusinessWorkflowRepo, flow domain.BusinessFlow) (domain.WorkflowDefinition, error) {
		compiler, err := h.compiler(p, resources, flow, allowed)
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
	type columnField struct {
		Key   string `json:"key"`
		Label string `json:"label"`
		Type  string `json:"type"`
	}
	type workApp struct {
		domain.BusinessApp
		FlowNames    map[string]string        `json:"flowNames"`
		ColumnFields map[string][]columnField `json:"columnFields"`
	}
	items := make([]workApp, 0, len(apps))
	releases := map[string]domain.BusinessFlow{}
	for _, app := range apps {
		item := workApp{app, map[string]string{}, map[string][]columnField{}}
		for _, id := range app.Flows {
			definition, found := releases[id]
			if !found {
				flow, err := h.repo.BusinessFlow(id)
				if err == nil && flow.ProjectID == p.ID && flow.Version > 0 {
					if release, err := h.repo.BusinessRelease(workReleaseID(id, flow.Version)); err == nil {
						definition = release.Definition
					}
				}
				releases[id] = definition
			}
			if definition.Name == "" {
				continue
			}
			item.FlowNames[id] = definition.Name
			for _, field := range definition.Fields {
				if field.Type != "attachment" && field.Type != "document" {
					item.ColumnFields[id] = append(item.ColumnFields[id], columnField{field.Key, field.Label, field.Type})
				}
			}
		}
		items = append(items, item)
	}
	c.JSON(200, items)
}

func (h *businessWorkflowHandlers) recentWorkFlows(c *gin.Context) {
	space, ok := h.space(c, c.Param("id"), false)
	if !ok {
		return
	}
	ids, err := h.repo.RecentBusinessFlows(space.ID, workActor(c).ID)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, append([]string{}, ids...))
}

func (h *businessWorkflowHandlers) saveApp(c *gin.Context) {
	var app domain.BusinessApp
	if !workBind(c, &app) {
		return
	}
	if _, ok := h.managedSpace(c, app.ProjectID); !ok {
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
			if field.Type != "attachment" && field.Type != "document" {
				availableColumns["field:"+field.Key] = true
				availableColumns["field:"+id+":"+field.Key] = true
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
