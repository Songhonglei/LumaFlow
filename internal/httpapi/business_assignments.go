package httpapi

import (
	"fmt"
	"slices"
	"strings"

	"agentflow/internal/access"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

func approvalAssignee(run domain.BusinessRun, node domain.BusinessNode) int64 {
	ids := node.Reviewers(run)
	if len(ids) > 0 {
		return ids[0]
	}
	return 0
}

func (h *businessWorkflowHandlers) workInbox(c *gin.Context) {
	space, ok := h.space(c, c.Param("id"), false)
	if !ok {
		return
	}
	items := []gin.H{}
	actor := workActor(c).ID
	platform := h.isPlatformAdmin(c.Request)
	if workState(space) != "active" || (!platform && !workDesign(workSpaceRole(space, actor))) {
		c.JSON(200, items)
		return
	}
	runs, err := h.repo.BusinessApprovalRuns(space.ID)
	if err != nil {
		workError(c, err)
		return
	}
	proxies, err := h.repo.BusinessProxies([]string{space.ID}, actor, false)
	if err != nil {
		workError(c, err)
		return
	}
	people := make(map[int64]workPerson)
	releases := make(map[string]domain.BusinessRelease)
	for _, run := range runs {
		release, found := releases[run.ReleaseID]
		if !found {
			release, err = h.repo.BusinessRelease(run.ReleaseID)
			if err != nil {
				continue
			}
			releases[run.ReleaseID] = release
		}
		if release.Number == 0 && run.OwnerID != actor && !h.managesRun(space, release, actor, platform) {
			continue
		}
		if release.Number > 0 {
			run.Proxies = proxies[space.ID]
		}
		item := h.runDetail(run, release, actor, false)
		if item["canReview"] != true {
			continue
		}
		originator, found := people[run.OwnerID]
		if !found {
			originator = h.workPerson(run.OwnerID)
			people[run.OwnerID] = originator
		}
		item["originator"] = originator
		items = append(items, item)
	}
	c.JSON(200, items)
}

func (h *businessWorkflowHandlers) spaceApprovals(c *gin.Context) {
	space, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	items, err := h.pendingSpaceApprovals(space.ID)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, items)
}

func (h *businessWorkflowHandlers) pendingSpaceApprovals(project string) ([]gin.H, error) {
	runs, err := h.repo.BusinessApprovalRuns(project)
	if err != nil {
		return nil, err
	}
	users := map[int64]string{}
	for _, user := range h.repo.Users() {
		users[user.ID] = user.LoginName
	}
	items := []gin.H{}
	for _, run := range runs {
		execution, exists := h.repo.RunState(run.EngineID())
		if !exists || domain.TerminalRunStatus(execution.Status) || execution.CancelRequested {
			continue
		}
		release, err := h.repo.BusinessRelease(run.ReleaseID)
		if err != nil || release.Number == 0 {
			continue
		}
		ds, err := h.repo.BusinessDecisions(run.ID)
		if err != nil {
			return nil, err
		}
		for _, node := range release.ExecutionDefinition().Nodes {
			current := execution.Nodes[node.ID]
			if node.Type != "approval" || current == nil || current.Status != "waiting_approval" {
				continue
			}
			for _, assignee := range run.PendingReviewers(node, current.Attempt, ds) {
				items = append(items, gin.H{"id": run.ID, "name": release.Definition.Name, "nodeId": node.ID, "nodeName": node.Name,
					"assignee": users[assignee], "assigneeId": assignee, "originator": users[run.OwnerID], "originatorId": run.OwnerID,
					"attempt": run.Attempt, "nodeAttempt": current.Attempt})
			}
		}
	}
	return items, nil
}

func (h *businessWorkflowHandlers) reassignApproval(c *gin.Context) {
	run, release, ok := h.visibleRun(c, c.Param("id"))
	if !ok || !workInteractive(c) {
		return
	}
	if !c.GetBool(workRunManagerKey) {
		workAbort(c, 403, "仅管理员可转派审批")
		return
	}
	space, _ := h.repo.Project(run.ProjectID)
	var req struct {
		NodeID, Reason       string
		Attempt, NodeAttempt int
		UserID, AssigneeID   int64
	}
	if !workBind(c, &req) {
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" || len([]rune(req.Reason)) > 100 || release.Number == 0 || req.UserID == run.OwnerID ||
		!access.WritableMember(workSpaceRole(space, req.UserID)) || !h.repo.BusinessAccountEnabled(req.UserID) {
		workAbort(c, 400, "请选择其他可审批成员并填写 1–100 字的转派原因")
		return
	}
	var node domain.BusinessNode
	for _, candidate := range release.ExecutionDefinition().Nodes {
		if candidate.ID == req.NodeID && candidate.Type == "approval" {
			node = candidate
			break
		}
	}
	if node.ID == "" || req.AssigneeID == req.UserID || !slices.Contains(node.Reviewers(run), req.AssigneeID) {
		workAbort(c, 409, "当前审批人已变化或与新审批人相同，请刷新")
		return
	}
	decisionID := fmt.Sprintf("%s:%d:%s:%d", run.ID, req.Attempt, node.ID, req.NodeAttempt)
	event := domain.BusinessAuditEvent{ActorID: workActor(c).ID, ProjectID: space.ID, Target: run.ID,
		Action: "task.assignment", Detail: fmt.Sprintf("%s：%d → %d。%s", node.ID, req.AssigneeID, req.UserID, req.Reason)}
	err := h.repo.ReassignBusinessApproval(run.ID, decisionID, node.ID, event, func(scoped *repo.BusinessWorkflowRepo, locked *domain.BusinessRun) error {
		execution, found := scoped.BusinessRunProgress(locked.EngineID())
		current := execution.Nodes[node.ID]
		ds, err := scoped.BusinessDecisions(locked.ID)
		if err != nil {
			return err
		}
		if !found || domain.TerminalRunStatus(execution.Status) || execution.CancelRequested || locked.Attempt != req.Attempt ||
			current == nil || current.Status != "waiting_approval" || current.Attempt != req.NodeAttempt ||
			!slices.Contains(locked.PendingReviewers(node, req.NodeAttempt, ds), req.AssigneeID) || slices.Contains(node.Reviewers(*locked), req.UserID) {
			return repo.ErrBusinessRevision
		}
		if locked.ApprovalAssignees == nil {
			locked.ApprovalAssignees = map[string]int64{}
		}
		key := node.ID
		if len(node.Assignees) > 0 {
			index := slices.Index(node.Reviewers(*locked), req.AssigneeID)
			key = fmt.Sprintf("%s@%d", node.ID, node.Assignees[index])
			for _, d := range ds {
				if d.Attempt == locked.Attempt && d.NodeID == node.ID && d.ActorID == req.UserID {
					return repo.ErrBusinessRevision
				}
			}
		}
		locked.ApprovalAssignees[key] = req.UserID
		return nil
	})
	if err != nil {
		workError(c, err)
		return
	}
	c.Status(204)
}
