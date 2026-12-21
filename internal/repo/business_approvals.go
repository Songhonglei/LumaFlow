package repo

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"agentflow/internal/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *BusinessWorkflowRepo) approvalSpace(id string) (domain.Project, error) {
	p := ProjectsRepo{deps: &deps{DB: r.db}}
	return p.projectWithMembersInTx(r.db, id)
}

func (r *BusinessWorkflowRepo) resolveDynamicReviewers(run *domain.BusinessRun, flow domain.BusinessFlow) error {
	var space domain.Project
	for _, n := range flow.Nodes {
		if n.Type != "approval" || n.ApprovalSource == "" {
			continue
		}
		if space.ID == "" {
			var err error
			space, err = r.approvalSpace(run.ProjectID)
			if err != nil {
				return err
			}
		}
		var id int64
		switch n.ApprovalSource {
		case "space_owner":
			id = space.OwnerID
		case "initiator":
			id = run.OwnerID
		case "flow_owner":
			current, err := r.BusinessFlow(flow.ID)
			if err != nil {
				return err
			}
			if current.ProjectID != space.ID {
				return ErrBusinessResource
			}
			id = current.OwnerID
		}
		if id <= 0 || !space.HasWritableMember(id) || !r.BusinessApproverEnabled(id) {
			return ErrBusinessResource
		}
		if run.ApprovalAssignees == nil {
			run.ApprovalAssignees = map[string]int64{}
		}
		run.ApprovalAssignees[n.ID] = id
	}
	return nil
}

func (r *BusinessWorkflowRepo) BusinessDelegation(space string, actor int64) (domain.BusinessDelegation, error) {
	var d domain.BusinessDelegation
	err := r.db.Where("project_id=? AND principal_id=?", space, actor).Take(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return d, err
}

func (r *BusinessWorkflowRepo) ChangeBusinessDelegation(d domain.BusinessDelegation) error {
	return r.WithBusinessResources(d.ProjectID, func(tx *BusinessWorkflowRepo) error {
		space, err := tx.approvalSpace(d.ProjectID)
		if err != nil {
			return err
		}
		if space.BusinessFrozen || space.ArchivedAt != nil || !space.HasWritableMember(d.PrincipalID) || !tx.BusinessApproverEnabled(d.PrincipalID) {
			return ErrBusinessRevision
		}
		ev := domain.BusinessAuditEvent{ProjectID: d.ProjectID, ActorID: d.PrincipalID, Target: fmt.Sprint(d.PrincipalID)}
		if d.DelegateID == 0 {
			res := tx.db.Where("project_id=? AND principal_id=?", d.ProjectID, d.PrincipalID).Delete(&domain.BusinessDelegation{})
			if res.Error != nil || res.RowsAffected == 0 {
				return res.Error
			}
			ev.Action = "approval.proxy.revoke"
		} else {
			if d.PrincipalID == d.DelegateID || !space.HasWritableMember(d.DelegateID) || !tx.BusinessApproverEnabled(d.DelegateID) || !d.StartsAt.Before(d.EndsAt) || !d.EndsAt.After(time.Now()) {
				return ErrBusinessRevision
			}
			ev.Action = "approval.proxy.set"
			ev.Detail = fmt.Sprintf("%d · %s — %s", d.DelegateID, d.StartsAt.Format(time.RFC3339), d.EndsAt.Format(time.RFC3339))
			if err := tx.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&d).Error; err != nil {
				return err
			}
		}
		return tx.db.Create(&ev).Error
	})
}

// Active proxies are always evaluated against current membership and account state.
func (r *BusinessWorkflowRepo) BusinessProxies(spaces []string, delegate int64, lock bool) (map[string]map[int64]int64, error) {
	out := map[string]map[int64]int64{}
	now := time.Now().UTC()
	var records []domain.BusinessDelegation
	q := r.db.Where("project_id IN ? AND starts_at <= ? AND ends_at > ?", spaces, now, now)
	if delegate > 0 {
		q = q.Where("delegate_id = ?", delegate)
	}
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Find(&records).Error; err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(records)*2)
	for _, d := range records {
		ids = append(ids, d.PrincipalID, d.DelegateID)
	}
	users := UsersRepo{deps: &deps{DB: r.db}}
	profiles, err := users.BusinessProfiles(ids)
	if err != nil {
		return nil, err
	}
	cached := map[string]domain.Project{}
	for _, d := range records {
		space, ok := cached[d.ProjectID]
		if !ok {
			var err error
			space, err = r.approvalSpace(d.ProjectID)
			if err != nil {
				return nil, err
			}
			cached[space.ID] = space
			out[space.ID] = map[int64]int64{}
		}
		if !space.BusinessFrozen && space.ArchivedAt == nil && space.HasWritableMember(d.PrincipalID) && space.HasWritableMember(d.DelegateID) && !profiles[d.PrincipalID].Disabled && !profiles[d.DelegateID].Disabled {
			out[d.ProjectID][d.PrincipalID] = d.DelegateID
		}
	}
	return out, nil
}

var ErrReminderCooldown = errors.New("已经催办，请在 10 分钟后再试")

// Called inside WithBusinessRunTransaction. Serialize the cooldown check
// and the notification writes with decisions and manual transfers.
func (r *BusinessWorkflowRepo) RemindBusinessGate(run domain.BusinessRun, release domain.BusinessRelease, n domain.BusinessNode, attempt int, actor int64) (int, error) {
	state, ok := r.BusinessRunProgress(run.EngineID())
	current := state.Nodes[n.ID]
	if !ok || state.CancelRequested || domain.TerminalRunStatus(state.Status) || current == nil || current.Status != "waiting_approval" || current.Attempt != attempt {
		return 0, ErrBusinessRevision
	}
	ds, err := r.BusinessDecisions(run.ID)
	if err != nil {
		return 0, err
	}
	gate := run.GateID(n.ID, attempt)
	var count int64
	if err := r.db.Model(&domain.BusinessAuditEvent{}).Where("target=? AND action=? AND detail=? AND created_at > ?", run.ID, "task.remind", gate, time.Now().UTC().Add(-10*time.Minute)).Count(&count).Error; err != nil {
		return 0, err
	}
	if count > 0 {
		return 0, ErrReminderCooldown
	}
	parties, err := r.BusinessProxies([]string{run.ProjectID}, 0, true)
	if err != nil {
		return 0, err
	}
	run.Proxies = parties[run.ProjectID]
	space, err := r.approvalSpace(run.ProjectID)
	if err != nil {
		return 0, err
	}
	ids := []int64{}
	for _, id := range run.PendingReviewers(n, attempt, ds) {
		for _, target := range []int64{id, run.Proxies[id]} {
			if target <= 0 || target == run.OwnerID || slices.Contains(ids, target) || !space.HasWritableMember(target) || !r.BusinessApproverEnabled(target) || run.ReviewSeat(n, attempt, ds, target) == 0 {
				continue
			}
			ids = append(ids, target)
		}
	}
	if len(ids) == 0 {
		return 0, ErrBusinessRevision
	}
	for _, id := range ids {
		if err := enqueueBusinessNotification(r.db, domain.BusinessNotification{ProjectID: run.ProjectID, OwnerID: id, RunID: run.ID, Attempt: run.Attempt, EventKey: uuid.NewString(), Name: release.Definition.Name, Status: "reminder"}); err != nil {
			return 0, err
		}
	}
	return len(ids), r.db.Create(&domain.BusinessAuditEvent{ProjectID: run.ProjectID, ActorID: actor, Target: run.ID, Action: "task.remind", Detail: gate}).Error
}

func (r *BusinessWorkflowRepo) BusinessReviewerActive(spaceID string, id int64) (bool, error) {
	p, err := r.approvalSpace(spaceID)
	if err != nil {
		return false, err
	}
	return !p.BusinessFrozen && p.ArchivedAt == nil && p.HasWritableMember(id) && r.BusinessApproverEnabled(id), nil
}
