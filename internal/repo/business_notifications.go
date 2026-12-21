package repo

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A per-space row serializes notification inserts to keep forward cursors
// ordered by commit even when workers finish tasks concurrently.
type businessNotificationHead struct {
	ProjectID string `gorm:"size:64;primaryKey"`
}

func enqueueBusinessNotification(tx *gorm.DB, notice domain.BusinessNotification) error {
	head := businessNotificationHead{ProjectID: notice.ProjectID}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&head).Error; err != nil {
		return err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&head, "project_id = ?", notice.ProjectID).Error; err != nil {
		return err
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&notice).Error
}

func enqueueBusinessRunOutcome(tx *gorm.DB, run domain.Run, event domain.RunEvent, seq int64) error {
	if run.WorkflowSnapshot.Business && run.WorkflowSnapshot.Version > 0 && event.Type == "node.started" {
		return recordBusinessFlowActivity(tx, run.WorkflowSnapshot.BusinessSubflowEntries[event.NodeID], event.Timestamp)
	}
	if !run.WorkflowSnapshot.Business || run.WorkflowSnapshot.Version < 1 || run.ExecutionContext.ResponsibleUserID <= 0 ||
		(event.Type != "run.succeeded" && event.Type != "run.failed" && event.Type != "gate.waiting") {
		return nil
	}
	suffix, found := strings.CutPrefix(run.ID, "luma-")
	if !found {
		return nil
	}
	last := strings.LastIndexByte(suffix, '-')
	if last < 1 {
		return nil
	}
	attempt, err := strconv.Atoi(suffix[last+1:])
	if err != nil || attempt < 1 {
		return nil
	}
	id := suffix[:last]
	flowID := strings.TrimSuffix(run.WorkflowSnapshot.ID, "-v"+strconv.Itoa(run.WorkflowSnapshot.Version))
	eventKey := fmt.Sprintf("%s:%d", run.ID, seq)
	kind := event.Type
	if kind == "gate.waiting" {
		if !slices.ContainsFunc(run.WorkflowSnapshot.Nodes, func(node domain.WorkflowNode) bool {
			return node.ID == event.NodeID && node.Type == "approval"
		}) {
			return nil
		}
		if node := run.Nodes[event.NodeID]; node != nil && node.Status == "waiting_approval" {
			automatic, err := reserveOwnerApproval(tx, run, id, attempt, event.NodeID, node.Attempt)
			if err != nil || automatic {
				return err
			}
		}
		kind = "approval.waiting"
	}
	if err := enqueueBusinessDelivery(tx, run.WorkflowSnapshot.ProjectID, flowID, id, event.NodeID, kind, eventKey, attempt, event.Timestamp); err != nil {
		return err
	}
	if kind == "approval.waiting" {
		return nil
	}
	return enqueueBusinessNotification(tx, domain.BusinessNotification{
		ProjectID: run.WorkflowSnapshot.ProjectID, OwnerID: run.ExecutionContext.ResponsibleUserID, RunID: suffix[:last],
		Name: run.WorkflowSnapshot.Name, Attempt: attempt, Status: strings.TrimPrefix(event.Type, "run."),
		EventKey: eventKey, CreatedAt: event.Timestamp,
	})
}

func (r *BusinessWorkflowRepo) BusinessNotifications(projectID string, ownerID int64, after uint64, replay bool) ([]domain.BusinessNotification, error) {
	items := []domain.BusinessNotification{}
	q := r.db.Where("project_id = ? AND owner_id = ?", projectID, ownerID).Limit(50)
	if replay {
		q = q.Where("id > ?", after).Order("id ASC")
	} else {
		q = q.Order("id DESC")
	}
	err := q.Find(&items).Error
	return items, err
}

func (r *BusinessWorkflowRepo) BusinessNotificationPage(projectID string, ownerID int64, before uint64, unreadOnly bool, size int) ([]domain.BusinessNotification, int64, error) {
	items := []domain.BusinessNotification{}
	scope := r.db.Model(&domain.BusinessNotification{}).Where("project_id = ? AND owner_id = ?", projectID, ownerID)
	var unread int64
	if err := scope.Session(&gorm.Session{}).Where("read_at IS NULL").Count(&unread).Error; err != nil {
		return nil, 0, err
	}
	if unreadOnly {
		scope = scope.Where("read_at IS NULL")
	}
	if before > 0 {
		scope = scope.Where("id < ?", before)
	}
	err := scope.Order("id DESC").Limit(size).Find(&items).Error
	return items, unread, err
}

func (r *BusinessWorkflowRepo) ReadAllBusinessNotifications(projectID string, ownerID int64) error {
	return r.db.Model(&domain.BusinessNotification{}).
		Where("project_id = ? AND owner_id = ? AND read_at IS NULL", projectID, ownerID).
		Update("read_at", time.Now().UTC()).Error
}

func (r *BusinessWorkflowRepo) ReadBusinessNotification(projectID string, ownerID int64, id uint64) error {
	q := r.db.Model(&domain.BusinessNotification{}).Where("project_id = ? AND owner_id = ? AND id = ?", projectID, ownerID, id)
	result := q.Where("read_at IS NULL").Update("read_at", time.Now().UTC())
	if result.Error != nil || result.RowsAffected != 0 {
		return result.Error
	}
	var item domain.BusinessNotification
	return r.db.Select("id").Where("project_id = ? AND owner_id = ? AND id = ?", projectID, ownerID, id).Take(&item).Error
}

// Reserve only at a newly reached formal gate. The decision and audit commit
// with the gate event. The usual recovery loop applies it after commit.
func reserveOwnerApproval(tx *gorm.DB, execution domain.Run, id string, attempt int, nodeID string, nodeAttempt int) (bool, error) {
	var run domain.BusinessRun
	if err := tx.Select("id", "project_id", "owner_id", "release_id", "approval_assignees").Where("id = ? AND attempt = ?", id, attempt).Take(&run).Error; err != nil {
		return false, err
	}
	if run.OwnerID != execution.ExecutionContext.ResponsibleUserID || run.ProjectID != execution.WorkflowSnapshot.ProjectID || run.ReleaseID != execution.WorkflowID {
		return false, nil
	}
	var release domain.BusinessRelease
	if err := tx.Take(&release, "id = ?", run.ReleaseID).Error; err != nil {
		return false, err
	}
	if release.Number <= 0 {
		return false, nil
	}
	for _, step := range release.ExecutionDefinition().Nodes {
		if step.ID != nodeID || step.Type != "approval" {
			continue
		}
		if !slices.Contains(step.Reviewers(run), run.OwnerID) {
			return false, nil
		}
		d := domain.BusinessDecision{ID: fmt.Sprintf("%s:%d:%s:%d", id, attempt, nodeID, nodeAttempt), RunID: id, Attempt: attempt, NodeID: nodeID, ActorID: run.OwnerID, Action: "approve", Note: "审批人与发起人相同，系统自动通过"}
		d.PrincipalID = run.OwnerID
		if step.ApprovalMode == "all" {
			d.Partial, d.Applied = true, true
			d.ID = fmt.Sprintf("%s@%d", d.ID, d.PrincipalID)
		}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&d)
		if result.Error != nil || result.RowsAffected == 0 {
			return true, result.Error
		}
		return !d.Partial, tx.Create(&domain.BusinessAuditEvent{ProjectID: run.ProjectID, Target: id, ActorID: run.OwnerID, Action: "task.approval.auto", Detail: d.ID + " · " + d.Note}).Error
	}
	return false, nil
}
