package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/access"
	"agentflow/internal/business"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func workReleaseID(flowID string, version int) string {
	return flowID + "-v" + strconv.Itoa(version)
}

func workHash(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:])
}

func (h *businessWorkflowHandlers) startRun(c *gin.Context) {
	var req struct {
		AppID     string         `json:"appId"`
		ReleaseID string         `json:"releaseId"`
		Input     map[string]any `json:"input"`
	}
	if !workBind(c, &req) {
		return
	}
	app, err := h.repo.BusinessApp(req.AppID)
	if err != nil {
		workError(c, err)
		return
	}
	p, ok := h.space(c, app.ProjectID, false)
	if !ok {
		return
	}
	if !h.isPlatformAdmin(c.Request) && !p.HasWritableMember(workActor(c).ID) {
		workAbort(c, 403, "当前账号只有查看权限")
		return
	}
	release, err := h.repo.BusinessRelease(req.ReleaseID)
	if err != nil || release.ProjectID != app.ProjectID || !slices.Contains(app.Flows, release.FlowID) || release.Number == 0 {
		workAbort(c, 403, "该工作台无法发起此流程版本")
		return
	}
	h.createRun(c, app.ID, release, req.Input)
}

func (h *businessWorkflowHandlers) testFlow(c *gin.Context) {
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
		workAbort(c, 403, "没有此流程的试跑权限")
		return
	}
	var req struct{ Input map[string]any }
	if !workBind(c, &req) {
		return
	}
	flow.Version = 0
	var invalid error
	allowed := h.flowAccess(c)
	release, err := h.repo.CompileBusinessTrial(flow, allowed, func(resources *repo.BusinessWorkflowRepo, flow domain.BusinessFlow) (domain.WorkflowDefinition, error) {
		compiler, err := h.compiler(p, resources, flow, allowed)
		if err != nil {
			return domain.WorkflowDefinition{}, err
		}
		wf, err := compiler.Compile(flow)
		invalid = err
		wf.ID = "bt-" + workHash(fmt.Sprintf("%s/%d/%d/%s", flow.ID, flow.Revision, workActor(c).ID, strings.TrimSpace(c.GetHeader("Idempotency-Key"))))[:40]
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

	h.createRun(c, "", release, req.Input)
}

func (h *businessWorkflowHandlers) createRun(c *gin.Context, appID string, release domain.BusinessRelease, input map[string]any) {
	actor := workActor(c)
	if run, ok := h.acceptBusinessRun(c, appID, release, actor.ID, input, nil); ok {
		c.JSON(202, h.runDetail(run, release, actor.ID, false))
	}
}

func (h *businessWorkflowHandlers) acceptBusinessRun(c *gin.Context, appID string, release domain.BusinessRelease, ownerID int64, input map[string]any, webhook *domain.BusinessWebhook) (domain.BusinessRun, bool) {
	values, err := business.ValidateInput(release.Definition, input)
	if err != nil {
		workAbort(c, 400, err.Error())
		return domain.BusinessRun{}, false
	}
	requestKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if requestKey == "" || len(requestKey) > 100 {
		workAbort(c, 400, "请提供提交编号")
		return domain.BusinessRun{}, false
	}
	keyScope := fmt.Sprintf("%s/%s/%d/", release.ProjectID, appID, ownerID)
	var webhookID string
	var webhookKeyRevision int
	if webhook != nil {
		webhookID, webhookKeyRevision = webhook.ID, webhook.KeyRevision
		keyScope = "webhook/" + webhookID + "/"
	}
	values, documents := business.SeparateDocuments(values)
	data, _ := json.Marshal(values)
	var audit []domain.BusinessAuditEvent
	if token, ok := workAgentCredential(c); ok {
		audit = []domain.BusinessAuditEvent{{ActorID: ownerID, ProjectID: release.ProjectID, Action: "task.submit", Detail: "Agent · " + token.ID}}
	}
	run := domain.BusinessRun{
		ID: uuid.NewString(), ProjectID: release.ProjectID, AppID: appID, WebhookID: webhookID, ReleaseID: release.ID, OwnerID: ownerID,
		RequestKey:  workHash(keyScope + requestKey),
		RequestHash: workHash(release.ID + ":" + string(data)), Attempt: 1, Input: values, Documents: documents,
	}
	if release.Number == 0 {
		run, err = h.repo.ReserveBusinessTrial(run, release, h.flowAccess(c))
	} else {
		run, err = h.repo.ReserveBusinessRun(run, release.ExecutionDefinition(), webhookKeyRevision, audit...)
	}
	if err != nil {
		workError(c, err)
		return domain.BusinessRun{}, false
	}
	run, err = h.launchBusinessRun(run.ID, false)
	if err != nil {
		workError(c, err)
		return domain.BusinessRun{}, false
	}
	return run, true
}

func (h *businessWorkflowHandlers) launchBusinessRun(id string, allowRetry bool) (domain.BusinessRun, error) {
	run, err := h.repo.BusinessRun(id)
	if err != nil {
		return run, err
	}
	if run.LaunchError != "" && !allowRetry {
		return run, nil
	}
	deadline, err := h.repo.ClaimBusinessLaunch(run, time.Now(), allowRetry)
	if err != nil {
		return run, err
	}
	if deadline == 0 {
		return h.repo.BusinessRun(id)
	}
	message, dispatchErr := h.dispatchBusinessRun(run)
	saved, err := h.repo.WithBusinessRun(id, func(current *domain.BusinessRun) error {
		if current.Attempt != run.Attempt || current.LaunchUntil != deadline {
			return repo.ErrBusinessRevision
		}
		current.LaunchUntil = 0
		if dispatchErr == nil {
			current.LaunchError = message
		}
		return nil
	})
	if err != nil {
		return saved, err
	}
	return saved, dispatchErr
}

func (h *businessWorkflowHandlers) dispatchBusinessRun(run domain.BusinessRun) (string, error) {
	release, err := h.repo.BusinessRelease(run.ReleaseID)
	if err != nil {
		return "", err
	}
	p, ok := h.repo.Project(run.ProjectID)
	if ok && (p.BusinessFrozen || p.ArchivedAt != nil) {
		return run.LaunchError, nil
	}
	if !ok || !h.repo.BusinessAccountEnabled(run.OwnerID) || !h.canStartAs(p, run.OwnerID) {
		return "发起人已失去工作空间权限", nil
	}
	data, err := json.Marshal(run.Input)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err = h.engine.StartBusinessWorkflow(ctx, release.Workflow, run.EngineID(), string(data), run.OwnerID); err != nil {
		log.Printf("Luma Flow release %s dispatch failed: %v", run.ReleaseID, err)
		return "启动流程失败，请检查执行环境后重试", nil
	}
	return "", nil
}

func (h *businessWorkflowHandlers) canStartAs(space domain.Project, id int64) bool {
	if space.HasWritableMember(id) {
		return true
	}
	user, ok := h.repo.User(id)
	return ok && h.repo.IsPlatformAdmin(user.LoginName)
}

func (h *businessWorkflowHandlers) managesRun(space domain.Project, release domain.BusinessRelease, actor int64, platform bool) bool {
	if platform || access.ManagesSpace(workSpaceRole(space, actor)) {
		return true
	}
	flow, err := h.repo.BusinessFlow(release.FlowID)
	return err == nil && workOwnsFlow(space, flow, actor)
}

const workRunManagerKey = "workRunManager"

func (h *businessWorkflowHandlers) visibleRun(c *gin.Context, id string) (domain.BusinessRun, domain.BusinessRelease, bool) {
	run, err := h.repo.BusinessRun(id)
	if err != nil {
		workError(c, err)
		return run, domain.BusinessRelease{}, false
	}
	if !checkAgentSpace(c, run.ProjectID) {
		return run, domain.BusinessRelease{}, false
	}
	space, found := h.repo.Project(run.ProjectID)
	actor, platform := workActor(c).ID, h.isPlatformAdmin(c.Request)
	read := c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead
	if !found || (!read && (space.ArchivedAt != nil || space.BusinessFrozen)) || (!platform && workSpaceRole(space, actor) == "") {
		workAbort(c, 403, "没有该工作空间的操作权限，或空间已暂停")
		return run, domain.BusinessRelease{}, false
	}
	if !read && !platform && !space.HasWritableMember(actor) {
		workAbort(c, 403, "当前账号只有查看权限")
		return run, domain.BusinessRelease{}, false
	}
	release, err := h.repo.BusinessRelease(run.ReleaseID)
	if err != nil {
		workError(c, err)
		return run, release, false
	}
	if _, ok := workAgentCredential(c); ok && release.Number == 0 {
		workAbort(c, 404, "未找到任务")
		return run, release, false
	}
	if release.Number > 0 {
		proxies, err := h.repo.BusinessProxies([]string{run.ProjectID}, actor, false)
		if err != nil {
			workError(c, err)
			return run, release, false
		}
		run.Proxies = proxies[run.ProjectID]
	}
	manager := h.managesRun(space, release, actor, platform)
	if !manager && !canReadBusinessRun(run, release, actor) && !h.repo.BusinessRunReviewedBy(run.ID, actor) {
		states, err := h.repo.BusinessRunListStates([]domain.BusinessRun{run})
		if err != nil || !canReviewAsProxy(run, release, actor, states[run.ID]) {
			workAbort(c, 404, "未找到任务")
			return run, release, false
		}
	}
	c.Set(workRunManagerKey, manager)
	return run, release, true
}

func canReadBusinessRun(run domain.BusinessRun, release domain.BusinessRelease, actor int64) bool {
	if run.OwnerID == actor {
		return true
	}
	if release.Number == 0 {
		return false
	}
	for _, node := range release.ExecutionDefinition().Nodes {
		if node.Type == "approval" && slices.Contains(node.Reviewers(run), actor) {
			return true
		}
	}
	return false
}

func (h *businessWorkflowHandlers) businessRuns(c *gin.Context) {
	actor, platform := workActor(c).ID, h.isPlatformAdmin(c.Request)
	project := c.Query("projectId")
	if token, ok := workAgentCredential(c); ok {
		if project != "" && !checkAgentSpace(c, project) {
			return
		}
		project = token.WorkSpaceID
	}
	spaces := map[string]domain.Project{}
	var projectIDs []string
	if c.Query("scope") == "all" && project == "" {
		for _, space := range h.repo.Projects() {
			if platform || workSpaceRole(space, actor) != "" {
				spaces[space.ID] = space
				projectIDs = append(projectIDs, space.ID)
			}
		}
	} else {
		space, ok := h.space(c, project, false)
		if !ok {
			return
		}
		spaces[space.ID] = space
		projectIDs = append(projectIDs, space.ID)
	}
	limit, paged, ok := workPageSize(c, repo.BusinessRunsPageSize)
	if !ok {
		return
	}
	from, until, ok := workDateRange(c)
	if !ok {
		return
	}
	respond := func(items []gin.H) {
		if !paged {
			c.JSON(200, items)
			return
		}
		var next string
		if len(items) > limit {
			items = items[:limit]
			next, _ = items[len(items)-1]["id"].(string)
		}
		c.JSON(200, gin.H{"items": items, "next": next})
	}
	out := []gin.H{}
	if len(projectIDs) == 0 {
		respond(out)
		return
	}
	maxResults := limit
	if paged {
		maxResults++
	}
	query := repo.BusinessRunQuery{ProjectIDs: projectIDs, AppID: c.Query("appId"), FlowID: c.Query("flowId"), From: from, Until: until}
	assigned := c.Query("assigned") == "true"
	query.Todo = assigned || c.Query("todo") == "true"
	if c.Query("mine") == "true" {
		query.OwnerID = actor
	}
	if cursor := c.Query("before"); cursor != "" {
		run, _, allowed := h.visibleRun(c, cursor)
		if !allowed {
			return
		}
		if _, found := spaces[run.ProjectID]; !found {
			workAbort(c, 404, "未找到任务")
			return
		}
		query.Before = &run
	}
	if query.AppID != "" && c.Query("includeTriggered") == "true" {
		app, err := h.repo.BusinessApp(query.AppID)
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && spaces[app.ProjectID].ID == "") {
			respond(out)
			return
		}
		if err != nil {
			workError(c, err)
			return
		}
		query.TriggeredFlows = app.Flows
	}
	var reviewed map[string]bool
	var restricted []string
	for _, space := range spaces {
		if !platform && !access.ManagesSpace(workSpaceRole(space, actor)) {
			restricted = append(restricted, space.ID)
		}
	}
	if len(restricted) != 0 {
		var err error
		reviewed, err = h.repo.BusinessReviewedRuns(restricted, actor)
		if err != nil {
			workError(c, err)
			return
		}
	}
	keyword := strings.ToLower(strings.TrimSpace(c.Query("q")))
	flowName := strings.ToLower(strings.TrimSpace(c.Query("flowName")))
	originator := strings.ToLower(strings.TrimSpace(c.Query("originator")))
	handler := strings.ToLower(strings.TrimSpace(c.Query("handler")))
	status, source := c.Query("status"), c.Query("source")
	query.Status = status
	people := map[int64]workPerson{}
	person := func(id int64) workPerson {
		if p, found := people[id]; found {
			return p
		}
		p := h.workPerson(id)
		people[id] = p
		return p
	}
	matchesPerson := func(id int64, keyword string) bool {
		if keyword == "" {
			return true
		}
		p := person(id)
		return strings.Contains(strings.ToLower(p.Name), keyword) ||
			strings.Contains(strings.ToLower(p.Account), keyword) || strconv.FormatInt(id, 10) == keyword
	}
	releases := map[string]domain.BusinessRelease{}
	proxies, err := h.repo.BusinessProxies(projectIDs, actor, false)
	if err != nil {
		workError(c, err)
		return
	}
	managed := map[string]bool{}
	for {
		runs, err := h.repo.BusinessRunsPage(query)
		if err != nil {
			workError(c, err)
			return
		}
		states, err := h.repo.BusinessRunListStates(runs)
		if err != nil {
			workError(c, err)
			return
		}
		for _, run := range runs {
			release, exists := releases[run.ReleaseID]
			if !exists {
				release, err = h.repo.BusinessRelease(run.ReleaseID)
				if err != nil {
					continue
				}
				releases[run.ReleaseID] = release
			}
			name := strings.ToLower(release.Definition.Name)
			if (source != "" && source != workRunSource(run, release)) ||
				!strings.Contains(name, flowName) ||
				(!strings.Contains(name, keyword) && !strings.Contains(strings.ToLower(run.ID), keyword)) {
				continue
			}
			space := spaces[run.ProjectID]
			manager, checked := managed[release.FlowID]
			if !checked {
				manager = h.managesRun(space, release, actor, platform)
				managed[release.FlowID] = manager
			}
			if release.Number > 0 {
				run.Proxies = proxies[run.ProjectID]
			}
			if !manager && !reviewed[run.ID] && !canReadBusinessRun(run, release, actor) && !canReviewAsProxy(run, release, actor, states[run.ID]) {
				continue
			}
			var pending workRunParticipants
			item := h.runProjection(run, release, actor, false, &pending, *states[run.ID])
			writable := workState(space) == "active" && (platform || workDesign(workSpaceRole(space, actor)))
			item["canReview"] = writable && item["canReview"] == true
			if (status != "" && item["status"] != status) ||
				(query.Todo && len(pending.handlers) == 0) ||
				(assigned && (!writable ||
					(item["canReview"] != true && !(item["status"] == "needs_input" && run.OwnerID == actor)))) {
				continue
			}
			if !matchesPerson(run.OwnerID, originator) ||
				(handler != "" && !slices.ContainsFunc(pending.handlers, func(id int64) bool { return matchesPerson(id, handler) })) {
				continue
			}
			handlers := make([]workPerson, 0, len(pending.handlers))
			for _, id := range pending.handlers {
				handlers = append(handlers, person(id))
			}
			if !pending.since.IsZero() {
				item["pendingSince"] = pending.since
			}
			item["originator"], item["currentHandlers"] = person(run.OwnerID), handlers
			item["projectId"], item["projectName"], item["canManage"] = space.ID, space.Name, manager
			out = append(out, item)
			if len(out) == maxResults {
				break
			}
		}
		if len(out) == maxResults || len(runs) < repo.BusinessRunsPageSize {
			break
		}
		query.Before = &runs[len(runs)-1]
	}
	respond(out)
}

func (h *businessWorkflowHandlers) businessRun(c *gin.Context) {
	run, release, ok := h.visibleRun(c, c.Param("id"))
	if !ok {
		return
	}
	c.JSON(200, h.runResponse(c, run, release))
}

func workRunSource(run domain.BusinessRun, release domain.BusinessRelease) string {
	switch {
	case release.Number == 0:
		return "trial"
	case run.WebhookID != "":
		return "webhook"
	case run.ScheduleID != "":
		return "schedule"
	default:
		return "manual"
	}
}

func (h *businessWorkflowHandlers) runResponse(c *gin.Context, run domain.BusinessRun, release domain.BusinessRelease) gin.H {
	out := h.runDetail(run, release, workActor(c).ID, true)
	out["projectId"] = run.ProjectID
	if space, found := h.repo.Project(run.ProjectID); found {
		out["spaceState"] = workState(space)
	}
	manager := c.GetBool(workRunManagerKey)
	out["canManage"] = manager
	if manager {
		execution, exists := h.repo.RunState(run.EngineID())
		if out["status"] == "failed" {
			failed, node := failedBusinessNode(release.ExecutionDefinition(), execution)
			out["canRetry"] = !exists || (node != nil && !businessConnectionRequiresReconciliation(failed.Type))
		}
		if release.Number > 0 && !execution.CancelRequested && !domain.TerminalRunStatus(execution.Status) {
			items := []gin.H{}
			ds, _ := h.repo.BusinessDecisions(run.ID)
			for _, node := range release.ExecutionDefinition().Nodes {
				current := execution.Nodes[node.ID]
				if node.Type == "approval" && current != nil && current.Status == "waiting_approval" {
					for _, assignee := range run.PendingReviewers(node, current.Attempt, ds) {
						items = append(items, gin.H{"nodeId": node.ID, "attempt": run.Attempt, "nodeAttempt": current.Attempt,
							"assigneeId": assignee})
					}
				}
			}
			out["assignments"] = items
		}
	}
	return out
}

func failedBusinessNode(definition domain.BusinessFlow, run domain.Run) (domain.BusinessNode, *domain.NodeRun) {
	for _, def := range definition.Nodes {
		if node := run.Nodes[def.ID]; node != nil && node.Status == "failed" {
			return def, node
		}
	}
	return domain.BusinessNode{}, nil
}

func businessConnectionRequiresReconciliation(kind string) bool {
	return kind == "external_agent" || kind == "api" || kind == "mcp"
}

type workNodeView struct {
	ID              string                       `json:"id"`
	Name            string                       `json:"name"`
	Type            string                       `json:"type"`
	SubflowID       string                       `json:"subflowId,omitempty"`
	Status          string                       `json:"status"`
	Attempt         int                          `json:"attempt"`
	Handler         string                       `json:"handler,omitempty"`
	Assignee        workPerson                   `json:"assignee,omitzero"`
	ApprovalMode    string                       `json:"approvalMode,omitempty"`
	PendingIDs      []int64                      `json:"pendingIds,omitempty"`
	PrincipalID     int64                        `json:"principalId,omitempty"`
	CanDecide       bool                         `json:"canDecide"`
	Note            string                       `json:"note,omitempty"`
	Receipt         string                       `json:"receipt,omitempty"`
	ExternalReceipt *domain.BusinessAgentReceipt `json:"externalReceipt,omitempty"`
	After           []string                     `json:"after,omitempty"`
	Route           string                       `json:"route,omitempty"`
}

func businessAutomaticHandler(node domain.BusinessNode, step domain.WorkflowNode, workflow domain.WorkflowDefinition) string {
	switch node.Type {
	case "agent":
		if agent := workflow.BusinessAgents[step.AgentID]; agent.Name != "" {
			return agent.Name
		}
		return "Agent 自动执行"
	case "external_agent", "api", "mcp", "llm":
		if name := business.NodeConnectionName(step.Script); name != "" {
			return name
		}
		if node.Type == "external_agent" {
			return "Agent 自动执行"
		}
	}
	return "系统执行"
}

type workRunParticipants struct {
	handlers []int64
	since    time.Time
}

func (h *businessWorkflowHandlers) runDetail(run domain.BusinessRun, release domain.BusinessRelease, actor int64, detail bool) gin.H {
	execution, _ := h.repo.RunWithNodes(run.EngineID())
	decisions, _ := h.repo.BusinessDecisions(run.ID)
	return h.runProjection(run, release, actor, detail, nil, repo.BusinessRunListState{Execution: execution, Decisions: decisions})
}

func (h *businessWorkflowHandlers) runProjection(run domain.BusinessRun, release domain.BusinessRelease, actor int64, detail bool, pending *workRunParticipants, state repo.BusinessRunListState) gin.H {
	execution, decisions := state.Execution, state.Decisions
	exists := execution.ID != ""
	status := execution.Status
	if execution.CancelRequested && !domain.TerminalRunStatus(status) {
		status = "cancelling"
	}
	if !exists {
		status = "queued"
		if run.LaunchError != "" {
			status = "failed"
		}
	}
	reviewItems := []gin.H{}
	decisionActors := map[string]int64{}
	for _, decision := range decisions {
		if decision.Attempt != run.Attempt {
			continue
		}

		decisionActors[decision.ID] = decision.ActorID
		if decision.Action == "return" && execution.Status == "cancelled" {
			status = "needs_input"
			if pending != nil && run.OwnerID > 0 {
				pending.handlers = []int64{run.OwnerID}
				pending.since = decision.CreatedAt
			}
		}
	}
	people := map[int64]workPerson{}
	personFor := func(id int64) workPerson {
		person, found := people[id]
		if !found {
			person = h.workPerson(id)
			people[id] = person
		}
		return person
	}
	steps := map[string]domain.WorkflowNode{}
	if detail {
		for _, step := range release.Workflow.Nodes {
			steps[step.ID] = step
		}
	}
	nodes := make([]workNodeView, 0, len(release.ExecutionDefinition().Nodes))
	canReview := false
	var pendingSince time.Time
	for _, node := range release.ExecutionDefinition().Nodes {
		view := workNodeView{ID: node.ID, Name: node.Name, Type: node.Type, SubflowID: release.Workflow.BusinessSubflowParents[node.ID], Status: "pending", After: node.After, Route: node.Route}
		if current := execution.Nodes[node.ID]; current != nil {
			view.Status, view.Attempt = current.Status, current.Attempt
			view.ExternalReceipt = current.BusinessReceipt
			if current.BusinessReceipt != nil {
				view.Receipt = current.BusinessReceipt.RequestID
			}
			if !execution.CancelRequested && !domain.TerminalRunStatus(execution.Status) && node.Type == "approval" && current.Status == "waiting_approval" {
				view.PendingIDs = run.PendingReviewers(node, current.Attempt, decisions)
				if pending != nil && len(view.PendingIDs) > 0 {
					for _, id := range view.PendingIDs {
						if !slices.Contains(pending.handlers, id) {
							pending.handlers = append(pending.handlers, id)
						}
					}
					if !current.StartedAt.IsZero() && (pending.since.IsZero() || current.StartedAt.Before(pending.since)) {
						pending.since = current.StartedAt
					}
				}
				if seat := run.ReviewSeat(node, current.Attempt, decisions, actor); seat > 0 && (run.OwnerID != actor || release.Number == 0) {
					view.PrincipalID = seat
					reviewItems = append(reviewItems, gin.H{"runId": run.ID, "nodeId": node.ID, "name": node.Name, "attempt": run.Attempt, "nodeAttempt": current.Attempt, "principalId": seat, "proxy": seat != actor})
					view.CanDecide, canReview = true, true
					if !current.StartedAt.IsZero() && (pendingSince.IsZero() || current.StartedAt.Before(pendingSince)) {
						pendingSince = current.StartedAt
					}
				}
			}
			if current.Status == "failed" {
				view.Note = "这一步执行失败，请检查输入或联系流程负责人"
				if note, marker, _ := strings.Cut(current.Error, "\n"); note == business.ConnectionAcceptedNote || note == business.ConnectionFailureNote || note == business.ConnectionUncertainNote {
					view.Note = note
					if view.Receipt == "" && node.Type == "external_agent" && (marker == business.ConnectionReceiptPrefix || note == business.ConnectionFailureNote) {
						view.Receipt = workHash(run.EngineID() + "/" + node.ID)
					}
				} else if businessConnectionRequiresReconciliation(node.Type) {
					view.Note = "调用未完成，请先到业务系统核对处理结果"
				} else if node.Type == "approval" {
					view.Note = "审批节点未能开始，请联系流程负责人"
				}
			}
		}
		if detail {
			if node.Type == "approval" {
				view.ApprovalMode = node.ApprovalMode
				assignee := approvalAssignee(run, node)
				if id := decisionActors[fmt.Sprintf("%s:%d:%s:%d", run.ID, run.Attempt, node.ID, view.Attempt)]; id > 0 {
					assignee = id
				}
				view.Assignee = personFor(assignee)
				view.Handler = view.Assignee.Name
				if view.Handler == "" {
					view.Handler = view.Assignee.Account
				}
				if view.Handler == "" {
					view.Handler = "待指定审批人"
					if assignee > 0 {
						view.Handler = fmt.Sprintf("用户 %d", assignee)
					}
				}
				if len(node.Assignees) > 0 {
					names := []string{}
					ids := view.PendingIDs
					if len(ids) == 0 {
						ids = node.Reviewers(run)
					}
					for _, id := range ids {
						p := personFor(id)
						name := p.Name
						if name == "" {
							name = p.Account
						}
						if name == "" {
							name = fmt.Sprint(id)
						}
						names = append(names, name)
					}
					view.Handler = strings.Join(names, "、")
					view.Assignee = workPerson{Name: view.Handler}
				}
			} else {
				view.Handler = businessAutomaticHandler(node, steps[node.ID], release.Workflow)
			}
		}
		nodes = append(nodes, view)
	}
	out := gin.H{
		"id": run.ID, "flowId": release.FlowID, "appId": run.AppID, "name": release.Definition.Name, "releaseId": release.ID,
		"version": release.Number, "ownerId": run.OwnerID, "status": status, "attempt": run.Attempt,
		"createdAt": run.CreatedAt, "updatedAt": execution.UpdatedAt, "isOwner": actor == run.OwnerID,
		"reviewItems": reviewItems, "canReview": canReview, "launchError": run.LaunchError, "source": workRunSource(run, release),
	}
	if !pendingSince.IsZero() {
		out["pendingSince"] = pendingSince
	}
	if run.ScheduleID != "" {
		out["scheduleId"] = run.ScheduleID
	}
	if run.WebhookID != "" {
		out["webhookId"] = run.WebhookID
	}
	summary, summaryLabels, summaryTypes := map[string]any{}, map[string]string{}, map[string]string{}
	for _, field := range release.Definition.Fields {
		if field.Type == "attachment" || field.Type == "document" {
			continue
		}
		summary[field.Key] = run.Input[field.Key]
		summaryLabels[field.Key] = field.Label
		summaryTypes[field.Key] = field.Type
	}
	out["summary"], out["summaryLabels"], out["summaryTypes"] = summary, summaryLabels, summaryTypes
	if !detail {
		return out
	}
	failed, failedNode := failedBusinessNode(release.ExecutionDefinition(), execution)
	out["canRetry"] = actor == run.OwnerID && status == "failed" &&
		(!exists || (failedNode != nil && !businessConnectionRequiresReconciliation(failed.Type)))
	out["nodes"], out["fields"] = nodes, release.Definition.Fields
	out["originator"] = personFor(run.OwnerID)
	type decisionRow struct {
		domain.BusinessDecision
		Principal workPerson `json:"principal,omitzero"`
		Actor     workPerson `json:"actor"`
		Automatic bool       `json:"automatic,omitempty"`
	}
	details := make([]decisionRow, 0, len(decisions))
	for _, decision := range decisions {
		var principal workPerson
		if decision.PrincipalID > 0 && decision.PrincipalID != decision.ActorID {
			principal = personFor(decision.PrincipalID)
		}
		details = append(details, decisionRow{decision, principal, personFor(decision.ActorID), release.Number > 0 && decision.ActorID == run.OwnerID && decision.Action == "approve"})
	}
	out["decisions"] = details
	input := map[string]any{}
	for _, field := range release.Definition.Fields {
		value, ok := run.Input[field.Key]
		if file, ok := value.(map[string]any); ok && (field.Type == "attachment" || field.Type == "document") {
			value = file["name"]
		}
		if ok {
			input[field.Key] = value
		}
	}
	out["input"] = input
	if documents, err := h.repo.BusinessDocuments(run.ID); err == nil && len(documents) != 0 {
		out["documents"] = documents
	}
	evidence := []gin.H{}
	allowed := map[string]bool{}
	for _, node := range release.Workflow.Nodes {
		for _, artifact := range node.ArtifactOutputs {
			allowed[node.ID+"/"+artifact.Name] = true
		}
	}
	for attempt := 1; attempt <= run.Attempt; attempt++ {
		runID := domain.BusinessEngineID(run.ID, attempt)
		projection, ok := h.repo.RunView(runID)
		if !ok {
			continue
		}
		for _, artifact := range projection.Artifacts {
			if !allowed[artifact.NodeID+"/"+artifact.Name] {
				continue
			}
			evidence = append(evidence, gin.H{"id": artifact.ID, "name": artifact.Name, "nodeId": artifact.NodeID,
				"sha256": artifact.SHA256, "attempt": attempt,
				"url": workAPI + "/runs/" + run.ID + "/evidence/" + artifact.ID + "?attempt=" + strconv.Itoa(attempt)})
		}
	}
	out["evidence"] = evidence
	return out
}

func (h *businessWorkflowHandlers) applyBusinessDecision(decision domain.BusinessDecision) {
	if decision.Applied {
		return
	}
	engineID := domain.BusinessEngineID(decision.RunID, decision.Attempt)
	current, err := h.repo.RunWithNodes(engineID)
	node := current.Nodes[decision.NodeID]
	if err != nil || node == nil || decision.ID != fmt.Sprintf("%s:%d:%s:%d", decision.RunID, decision.Attempt, decision.NodeID, node.Attempt) {
		return
	}
	if decision.Action == "return" {
		if current.Status != "cancelled" && !current.CancelRequested && !domain.TerminalRunStatus(current.Status) {
			_ = h.engine.Cancel(engineID)
		}
		if latest, err := h.repo.RunWithNodes(engineID); err == nil && latest.Status == "cancelled" {
			_ = h.repo.ApplyBusinessDecision(decision.ID)
		}
		return
	}
	if node.Status == "waiting_approval" && !domain.TerminalRunStatus(current.Status) && !current.CancelRequested {
		context := fmt.Sprintf("Luma Flow 复核人 #%d\n%s", decision.ActorID, decision.Note)
		expect := engine.NodeExpectation{NodeID: node.NodeID, Status: node.Status, Attempt: node.Attempt}
		if current.WorkflowSnapshot.Business && current.WorkflowSnapshot.Version > 0 && decision.ActorID == current.ExecutionContext.ResponsibleUserID {
			_ = h.engine.ApproveBusinessOwner(engineID, node.NodeID, decision.Note, expect)
		} else {
			_ = h.engine.Approve(engineID, node.NodeID, context, expect)
		}
	}
	if latest, err := h.repo.RunWithNodes(engineID); err == nil {
		if n := latest.Nodes[decision.NodeID]; n != nil && n.Attempt == node.Attempt && n.Status == "succeeded" {
			_ = h.repo.ApplyBusinessDecision(decision.ID)
		}
	}
}

func businessRunAudit(c *gin.Context, run domain.BusinessRun, action string) domain.BusinessAuditEvent {
	event := domain.BusinessAuditEvent{ActorID: workActor(c).ID, ProjectID: run.ProjectID, Target: run.ID, Action: action}
	if token, ok := workAgentCredential(c); ok {
		event.Detail = "Agent · " + token.ID
	}
	return event
}

func (h *businessWorkflowHandlers) recordBusinessRetry(c *gin.Context, run domain.BusinessRun) {
	if err := h.repo.RecordBusinessAudit(businessRunAudit(c, run, "task.retry")); err != nil {
		log.Printf("Luma Flow could not record audit for task retry: %v", err)
	}
}

func (h *businessWorkflowHandlers) resubmit(c *gin.Context) {
	run, release, ok := h.visibleRun(c, c.Param("id"))
	if !ok {
		return
	}
	if run.OwnerID != workActor(c).ID && !c.GetBool(workRunManagerKey) {
		workAbort(c, 403, "由经办人补充材料")
		return
	}
	var req struct {
		Attempt         int
		Input           map[string]any
		KeepAttachments []string
	}
	if !workBind(c, &req) {
		return
	}
	if req.Input == nil {
		req.Input = make(map[string]any)
	}
	for _, field := range release.Definition.Fields {
		if (field.Type != "attachment" && field.Type != "document") || !slices.Contains(req.KeepAttachments, field.Key) {
			continue
		}
		if _, replaced := req.Input[field.Key]; replaced || run.Input[field.Key] == nil {
			continue
		}
		if field.Type == "document" {
			doc, err := h.repo.BusinessDocument(run.ID, run.Attempt, field.Key)
			if err != nil {
				workError(c, err)
				return
			}
			req.Input[field.Key] = map[string]any{"name": doc.Name, "base64": base64.StdEncoding.EncodeToString(doc.Data)}
		} else {
			req.Input[field.Key] = run.Input[field.Key]
		}
	}
	input, err := business.ValidateInput(release.Definition, req.Input)
	if err != nil {
		workAbort(c, 400, err.Error())
		return
	}
	run, err = h.repo.WithBusinessRunTransaction(run.ID, func(tx *repo.BusinessWorkflowRepo, saved *domain.BusinessRun) error {
		progress, ok := tx.BusinessRunProgress(saved.EngineID())
		decisions, err := tx.BusinessDecisions(saved.ID)
		if err != nil {
			return err
		}
		if saved.Attempt != req.Attempt || !ok || progress.Status != "cancelled" || !slices.ContainsFunc(decisions, func(d domain.BusinessDecision) bool { return d.Attempt == saved.Attempt && d.Action == "return" }) {
			return repo.ErrBusinessRevision
		}
		saved.PriorRuns = append(saved.PriorRuns, saved.EngineID())
		saved.Attempt++
		saved.LaunchUntil = 0
		saved.Input, saved.Documents = business.SeparateDocuments(input)
		saved.LaunchError = ""
		return nil
	}, businessRunAudit(c, run, "task.resubmit"))
	if err != nil {
		workError(c, err)
		return
	}
	run, err = h.launchBusinessRun(run.ID, false)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(202, h.runResponse(c, run, release))
}

func (h *businessWorkflowHandlers) retryBusinessRun(c *gin.Context) {
	run, release, ok := h.visibleRun(c, c.Param("id"))
	if !ok {
		return
	}
	if run.OwnerID != workActor(c).ID && !c.GetBool(workRunManagerKey) {
		workAbort(c, 403, "只有经办人可以重试")
		return
	}
	current, exists := h.repo.RunState(run.EngineID())
	if !exists && run.LaunchError != "" {
		var err error
		run, err = h.launchBusinessRun(run.ID, true)
		if err != nil {
			workError(c, err)
			return
		}
		h.recordBusinessRetry(c, run)
		c.JSON(202, h.runResponse(c, run, release))
		return
	}
	if !exists || current.Status != "failed" {
		workAbort(c, 409, "当前状态无法重试")
		return
	}
	def, node := failedBusinessNode(release.ExecutionDefinition(), current)
	if node == nil {
		workAbort(c, 409, "未找到可重试的步骤")
		return
	}
	if businessConnectionRequiresReconciliation(def.Type) {
		workAbort(c, 409, "连接调用的结果可能已生效，请先核对业务系统")
		return
	}
	expect := engine.NodeExpectation{NodeID: node.NodeID, Status: node.Status, Attempt: node.Attempt}
	if err := h.engine.RetryContext(c.Request.Context(), run.EngineID(), node.NodeID, "经办人重试", "", expect); err != nil {
		workAbort(c, 409, "暂时无法重试，请刷新后检查状态")
		return
	}
	h.recordBusinessRetry(c, run)
	c.JSON(202, h.runResponse(c, run, release))
}

func (h *businessWorkflowHandlers) cancelBusinessRun(c *gin.Context) {
	run, release, ok := h.visibleRun(c, c.Param("id"))
	if !ok {
		return
	}
	if run.OwnerID != workActor(c).ID && !c.GetBool(workRunManagerKey) {
		workAbort(c, 403, "只有经办人可以取消任务")
		return
	}
	var current domain.Run
	var queued bool
	run, err := h.repo.WithBusinessRunTransaction(run.ID, func(tx *repo.BusinessWorkflowRepo, saved *domain.BusinessRun) error {
		if saved.Attempt != run.Attempt {
			return repo.ErrBusinessRevision
		}
		var err error
		current, queued, err = tx.RequestBusinessCancellation(*saved)
		return err
	}, businessRunAudit(c, run, "task.cancel"))
	if err != nil {
		workAbort(c, 409, "任务已更新或存在待同步的审批，请刷新")
		return
	}
	if current.ID != "" {
		if err := h.engine.SettleCancellation(current, queued); err != nil {
			log.Printf("Luma Flow cancellation pending for %s: %T", current.ID, err)
		}
	}
	c.JSON(202, h.runResponse(c, run, release))
}

func (h *businessWorkflowHandlers) evidence(c *gin.Context) {
	run, release, ok := h.visibleRun(c, c.Param("id"))
	if !ok {
		return
	}
	attempt, err := strconv.Atoi(c.Query("attempt"))
	if err != nil || attempt <= 0 || attempt > run.Attempt {
		workAbort(c, 404, "未找到该次运行的产物")
		return
	}
	artifact, ok := h.repo.Artifact(domain.BusinessEngineID(run.ID, attempt), c.Param("artifact"))
	for _, node := range release.Workflow.Nodes {
		for _, contract := range node.ArtifactOutputs {
			if ok && node.ID == artifact.NodeID && contract.Name == artifact.Name {
				c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": contract.Name + ".json"}))
				c.Header("Cache-Control", "no-store")
				c.Data(200, "application/json; charset=utf-8", []byte(artifact.Content))
				return
			}
		}
	}
	workAbort(c, 404, "未找到该次运行的产物")
}

func (h *businessWorkflowHandlers) recoverBusinessWork(ctx context.Context, gate <-chan struct{}) {
	if gate != nil {
		select {
		case <-ctx.Done():
			return
		case <-gate:
		}
	}
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	var cursor *domain.BusinessDecision
	for {
		h.dispatchBusinessSchedules(time.Now().UTC())
		cursor = h.recoverApprovalBatch(ctx, cursor)
		runs, err := h.repo.PendingBusinessRuns()
		if err != nil {
			log.Printf("Luma Flow pending run scan failed: %T", err)
		}
		for _, run := range runs {
			_, _ = h.launchBusinessRun(run.ID, false)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Rotate through the durable backlog even when the oldest decisions cannot
// be applied. Restarting the scan also picks up decisions inserted behind it.
func (h *businessWorkflowHandlers) recoverApprovalBatch(ctx context.Context, cursor *domain.BusinessDecision) *domain.BusinessDecision {
	decisions, err := h.repo.PendingBusinessDecisionsAfter(cursor)
	if err != nil {
		log.Printf("Luma Flow decision scan failed: %T", err)
		return cursor
	}
	for _, decision := range decisions {
		if ctx.Err() != nil {
			return cursor
		}
		h.applyBusinessDecision(decision)
	}
	if len(decisions) < 32 {
		return nil
	}
	return &decisions[len(decisions)-1]
}
