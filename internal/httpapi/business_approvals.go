package httpapi

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

type workDecisionRequest struct {
	PrincipalID int64  `json:"principalId"`
	RunID       string `json:"runId"`
	NodeID      string `json:"nodeId"`
	Attempt     int    `json:"attempt"`
	NodeAttempt int    `json:"nodeAttempt"`
	Action      string `json:"action"`
	Note        string `json:"note"`
}

var errReviewForbidden = errors.New("当前审批未分配给你，或授权已失效")
var errReviewInvalid = errors.New("请选择批准或退回，退回时请填写原因，意见最多 1000 字")

func (h *businessWorkflowHandlers) decide(c *gin.Context) {
	run, release, ok := h.visibleRun(c, c.Param("id"))
	if !ok {
		return
	}
	var req workDecisionRequest
	if !workBind(c, &req) {
		return
	}
	saved, _, err := h.recordApproval(c, run, release, req)
	switch {
	case errors.Is(err, errReviewForbidden):
		workAbort(c, 403, err.Error())
	case errors.Is(err, errReviewInvalid):
		workAbort(c, 400, err.Error())
	case err != nil:
		workError(c, err)
	default:
		c.JSON(200, h.runResponse(c, saved, release))
	}
}

func (h *businessWorkflowHandlers) recordApproval(c *gin.Context, run domain.BusinessRun, release domain.BusinessRelease, req workDecisionRequest) (domain.BusinessRun, domain.BusinessDecision, error) {
	actor := workActor(c).ID
	var result domain.BusinessDecision
	req.Note = strings.TrimSpace(req.Note)
	if (req.Action != "approve" && req.Action != "return") || (req.Action == "return" && req.Note == "") || len([]rune(req.Note)) > 1000 {
		return run, result, errReviewInvalid
	}
	if actor == run.OwnerID && release.Number > 0 {
		return run, result, errReviewForbidden
	}
	nodes := release.ExecutionDefinition().Nodes
	i := slices.IndexFunc(nodes, func(n domain.BusinessNode) bool { return n.ID == req.NodeID && n.Type == "approval" })
	if i < 0 {
		return run, result, errReviewForbidden
	}
	step := nodes[i]
	saved, err := h.repo.WithBusinessRunTransaction(run.ID, func(tx *repo.BusinessWorkflowRepo, r *domain.BusinessRun) error {
		if r.Attempt != req.Attempt || r.ReleaseID != release.ID {
			return repo.ErrBusinessRevision
		}
		allowed, err := tx.BusinessReviewerActive(r.ProjectID, actor)
		if err != nil {
			return err
		}
		if !allowed {
			return errReviewForbidden
		}
		if release.Number > 0 && !slices.Contains(step.Reviewers(*r), actor) {
			proxies, err := tx.BusinessProxies([]string{r.ProjectID}, actor, true)
			if err != nil {
				return err
			}
			r.Proxies = proxies[r.ProjectID]
		}
		ds, err := tx.BusinessDecisions(r.ID)
		if err != nil {
			return err
		}
		gate := r.GateID(step.ID, req.NodeAttempt)
		for _, d := range ds {
			if (d.ID == gate || (d.Partial && strings.HasPrefix(d.ID, gate+"@"))) && d.ActorID == actor {
				if d.Action != req.Action || d.Note != req.Note || (req.PrincipalID != 0 && d.PrincipalID != 0 && req.PrincipalID != d.PrincipalID) {
					return repo.ErrBusinessRevision
				}
				result = d
				return nil
			}
		}
		for _, d := range ds {
			if d.ID == gate || (d.Attempt == r.Attempt && d.Action == "return") {
				return repo.ErrBusinessRevision
			}
		}
		seat := r.ReviewSeat(step, req.NodeAttempt, ds, actor)
		if seat == 0 || (req.PrincipalID != 0 && req.PrincipalID != seat) {
			return errReviewForbidden
		}
		current, found := tx.BusinessRunProgress(r.EngineID())
		node := current.Nodes[step.ID]
		if !found || domain.TerminalRunStatus(current.Status) || current.CancelRequested || node == nil || node.Status != "waiting_approval" || node.Attempt != req.NodeAttempt {
			return repo.ErrBusinessRevision
		}
		decision := domain.BusinessDecision{ID: gate, RunID: r.ID, Attempt: r.Attempt, NodeID: step.ID, ActorID: actor, PrincipalID: seat, Action: req.Action, Note: req.Note}
		if step.ApprovalMode == "all" && req.Action == "approve" && len(r.PendingReviewers(step, req.NodeAttempt, ds)) > 1 {
			decision.Partial, decision.Applied = true, true
			decision.ID = fmt.Sprintf("%s@%d", gate, seat)
		}
		audit := businessRunAudit(c, *r, "task.approval."+req.Action)
		audit.Detail = strings.TrimSpace(fmt.Sprintf("%s %s · 审批人 %d", audit.Detail, decision.ID, seat))
		result, err = tx.ReserveBusinessDecision(decision, audit)
		if err == nil && (result.ActorID != actor || result.Action != req.Action || result.Note != req.Note) {
			return repo.ErrBusinessRevision
		}
		return err
	})
	if err != nil {
		return saved, result, err
	}
	if !result.Applied {
		h.applyBusinessDecision(result)
		if updated, err := h.repo.BusinessDecision(result.ID); err == nil {
			result = updated
		}
	}
	return saved, result, nil
}

// Each gate has its own transaction and result. Retrying the same successful
// item returns its original decision even after the engine has moved on.
func (h *businessWorkflowHandlers) batchDecide(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	var req struct {
		Items        []workDecisionRequest
		Action, Note string
	}
	if !workBind(c, &req) {
		return
	}
	if len(req.Items) < 1 || len(req.Items) > 50 || (req.Action != "approve" && req.Action != "return") || (req.Action == "return" && strings.TrimSpace(req.Note) == "") || len([]rune(req.Note)) > 1000 {
		workAbort(c, 400, "每次选择 1–50 个审批节点，退回须填写原因，意见最多 1000 字")
		return
	}
	type reviewProgress struct {
		entry   gin.H
		run     domain.BusinessRun
		step    domain.BusinessNode
		attempt int
	}
	var partial []reviewProgress
	var runs []domain.BusinessRun
	out := []gin.H{}
	for _, item := range req.Items {
		entry := gin.H{"runId": item.RunID, "nodeId": item.NodeID, "status": "failed", "error": "任务不可用或无审批权限"}
		out = append(out, entry)
		run, err := h.repo.BusinessRun(item.RunID)
		if err != nil || run.ProjectID != p.ID {
			continue
		}
		release, err := h.repo.BusinessRelease(run.ReleaseID)
		if err != nil || release.Number <= 0 || release.ProjectID != p.ID {
			continue
		}
		item.Action, item.Note = req.Action, req.Note
		saved, d, err := h.recordApproval(c, run, release, item)
		if err != nil {
			if errors.Is(err, repo.ErrBusinessRevision) {
				entry["error"] = "待办已变化，请刷新"
			}
			continue
		}
		delete(entry, "error")
		entry["action"], entry["decidedAt"], entry["principalId"] = d.Action, d.CreatedAt, d.PrincipalID
		entry["status"] = "pending"
		if d.Applied {
			entry["status"] = "applied"
		}
		if d.Partial {
			entry["status"] = "voted"
			for _, step := range release.ExecutionDefinition().Nodes {
				if step.ID == item.NodeID {
					partial = append(partial, reviewProgress{entry, saved, step, item.NodeAttempt})
					runs = append(runs, saved)
					break
				}
			}
		}
	}
	// A replayed countersignature can belong to a node that already closed.
	// Only report outstanding reviewers when the same gate is still waiting.
	if len(partial) > 0 {
		states, err := h.repo.BusinessRunListStates(runs)
		if err == nil {
			for _, info := range partial {
				state := states[info.run.ID]
				if state == nil || state.Execution.CancelRequested || domain.TerminalRunStatus(state.Execution.Status) {
					continue
				}
				node := state.Execution.Nodes[info.step.ID]
				if node == nil || node.Attempt != info.attempt || node.Status != "waiting_approval" {
					continue
				}
				if n := len(info.run.PendingReviewers(info.step, node.Attempt, state.Decisions)); n > 0 {
					info.entry["remaining"] = n
				}
			}
		}
	}
	c.JSON(200, gin.H{"items": out})
}

func (h *businessWorkflowHandlers) myDelegation(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok || !workInteractive(c) {
		return
	}
	actor := workActor(c).ID
	if !p.HasWritableMember(actor) {
		workAbort(c, 403, "仅空间可审批成员可设置代理")
		return
	}
	if c.Request.Method == "GET" {
		item, err := h.repo.BusinessDelegation(p.ID, actor)
		if err != nil {
			workError(c, err)
			return
		}
		c.JSON(200, item)
		return
	}
	d := domain.BusinessDelegation{ProjectID: p.ID, PrincipalID: actor}
	if c.Request.Method == "PUT" {
		var body struct {
			DelegateID       int64
			StartsAt, EndsAt time.Time
		}
		if !workBind(c, &body) {
			return
		}
		if body.StartsAt.IsZero() {
			body.StartsAt = time.Now()
		}
		if body.DelegateID == actor || !p.HasWritableMember(body.DelegateID) || !body.EndsAt.After(time.Now()) || !body.EndsAt.After(body.StartsAt) {
			workAbort(c, 400, "请选择另一位可审批成员和有效时间段")
			return
		}
		d.DelegateID, d.StartsAt, d.EndsAt = body.DelegateID, body.StartsAt.UTC(), body.EndsAt.UTC()
	}
	if err := h.repo.ChangeBusinessDelegation(d); err != nil {
		workError(c, err)
		return
	}
	c.Status(204)
}

func (h *businessWorkflowHandlers) remindApproval(c *gin.Context) {
	run, release, ok := h.visibleRun(c, c.Param("id"))
	if !ok {
		return
	}
	if release.Number == 0 || (workActor(c).ID != run.OwnerID && !c.GetBool(workRunManagerKey)) {
		workAbort(c, 403, "仅发起人或管理员可催办正式任务")
		return
	}
	var req workDecisionRequest
	if !workBind(c, &req) {
		return
	}
	count := 0
	_, err := h.repo.WithBusinessRunTransaction(run.ID, func(tx *repo.BusinessWorkflowRepo, r *domain.BusinessRun) error {
		if r.Attempt != req.Attempt {
			return repo.ErrBusinessRevision
		}
		for _, n := range release.ExecutionDefinition().Nodes {
			if n.Type == "approval" && n.ID == req.NodeID {
				var err error
				count, err = tx.RemindBusinessGate(*r, release, n, req.NodeAttempt, workActor(c).ID)
				return err
			}
		}
		return repo.ErrBusinessRevision
	})
	if errors.Is(err, repo.ErrReminderCooldown) {
		workAbort(c, 429, err.Error())
		return
	}
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(200, gin.H{"notified": count})
}

// Delegation allows access only while there is a matching live gate.
func canReviewAsProxy(run domain.BusinessRun, release domain.BusinessRelease, actor int64, state *repo.BusinessRunListState) bool {
	if release.Number <= 0 || actor == run.OwnerID || state == nil || state.Execution.CancelRequested || domain.TerminalRunStatus(state.Execution.Status) {
		return false
	}
	for _, n := range release.ExecutionDefinition().Nodes {
		current := state.Execution.Nodes[n.ID]
		if n.Type == "approval" && current != nil && current.Status == "waiting_approval" && run.ReviewSeat(n, current.Attempt, state.Decisions, actor) > 0 {
			return true
		}
	}
	return false
}
