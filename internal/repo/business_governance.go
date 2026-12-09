package repo

import (
	"agentflow/internal/access"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *BusinessWorkflowRepo) RecordBusinessAudit(event domain.BusinessAuditEvent) error {
	return r.db.Create(&event).Error
}

type BusinessAuditFilter struct {
	Project, Action, Target string
	Actors                  []int64
	From, Until             time.Time
	Before                  int64
	Limit                   int
}

func (r *BusinessWorkflowRepo) BusinessAudit(filter BusinessAuditFilter) ([]domain.BusinessAuditEvent, error) {
	rows := []domain.BusinessAuditEvent{}
	const targetName = `COALESCE(ch.name, sub.name, flow.name, alert.flow_name,
		CASE WHEN audit.action LIKE 'monitor.rule.%' THEN CASE audit.detail
			WHEN 'stalled' THEN '节点无进展'
			WHEN 'approval_overdue' THEN '审批超时'
			WHEN 'approval_apply' THEN '审批生效异常'
			WHEN 'idle' THEN '流程闲置'
		END END, '')`
	q := r.db.Table("business_audit_events AS audit").
		Select("audit.*, " + targetName + " AS target_name").
		Joins("LEFT JOIN business_notification_channels ch ON ch.id = audit.target AND audit.project_id = '' AND audit.action LIKE 'notification.channel.%'").
		Joins("LEFT JOIN business_subscriptions sub ON sub.id = audit.target AND sub.project_id = audit.project_id AND audit.action LIKE 'notification.subscription.%'").
		Joins("LEFT JOIN business_flows flow ON flow.id = audit.target AND flow.project_id = audit.project_id AND (audit.action LIKE 'flow.%' OR audit.action LIKE 'monitor.rule.%')").
		Joins("LEFT JOIN business_monitor_alerts alert ON alert.id = audit.target AND alert.project_id = audit.project_id AND audit.action IN ('monitor.acknowledge', 'monitor.snooze', 'monitor.resolve')").
		Order("audit.id DESC").Limit(filter.Limit)
	if filter.Project != "" {
		q = q.Where("audit.project_id = ?", filter.Project)
	}
	if filter.Action != "" {
		q = q.Where("audit.action = ?", filter.Action)
	}
	if filter.Actors != nil {
		q = q.Where("audit.actor_id IN ?", filter.Actors)
	}
	if filter.Target != "" {
		keyword := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(filter.Target)) + "%"
		q = q.Where("(LOWER(audit.target) LIKE ? ESCAPE '!' OR LOWER(audit.detail) LIKE ? ESCAPE '!' OR LOWER("+targetName+") LIKE ? ESCAPE '!')", keyword, keyword, keyword)
	}
	if !filter.From.IsZero() {
		q = q.Where("audit.created_at >= ?", filter.From)
	}
	if !filter.Until.IsZero() {
		q = q.Where("audit.created_at < ?", filter.Until)
	}
	if filter.Before > 0 {
		q = q.Where("audit.id < ?", filter.Before)
	}
	err := q.Find(&rows).Error
	return rows, err
}

func (r *BusinessWorkflowRepo) SetBusinessFlowOwner(project, id string, target, actor int64) error {
	return r.WithBusinessResources(project, func(scoped *BusinessWorkflowRepo) error {
		tx := scoped.db
		var flow domain.BusinessFlow
		if err := tx.Where("id = ? AND project_id = ?", id, project).Take(&flow).Error; err != nil {
			return err
		}
		if flow.OwnerID == target {
			return nil
		}
		if err := tx.Model(&flow).Update("owner_id", target).Error; err != nil {
			return err
		}
		return tx.Create(&domain.BusinessAuditEvent{ProjectID: project, ActorID: actor, Target: id,
			Action: "flow.owner", Detail: strconv.FormatInt(target, 10)}).Error
	})
}

var ErrBusinessFlowAdmin = errors.New("invalid workflow administrator")

func (r *BusinessWorkflowRepo) SetBusinessFlowAdmins(project, id string, actor int64, ids, expected []int64, allowed func(domain.Project, domain.BusinessFlow) bool) error {
	return r.WithBusinessResources(project, func(scoped *BusinessWorkflowRepo) error {
		tx := scoped.db
		var flow domain.BusinessFlow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND project_id = ?", id, project).Take(&flow).Error; err != nil {
			return err
		}
		projects := ProjectsRepo{deps: &deps{DB: tx}}
		space, err := projects.projectWithMembersInTx(tx, project)
		if err != nil {
			return err
		}
		if space.BusinessFrozen || space.ArchivedAt != nil || !allowed(space, flow) || !slices.Equal(flow.AdminIDs, expected) {
			return ErrBusinessRevision
		}
		for _, id := range ids {
			role := access.SpaceRole(space.OwnerID, id, domain.ProjectMemberRole(space, id))
			if !access.WritableMember(role) || !scoped.BusinessApproverEnabled(id) {
				return ErrBusinessFlowAdmin
			}
		}
		ids = slices.DeleteFunc(ids, func(id int64) bool { return id == flow.OwnerID })
		flow.AdminIDs = ids
		if err := tx.Select("admin_ids").Updates(&flow).Error; err != nil {
			return err
		}
		return tx.Create(&domain.BusinessAuditEvent{ProjectID: project, ActorID: actor, Target: id,
			Action: "flow.admins", Detail: string(mustJSON(ids))}).Error
	})
}

func (r *BusinessWorkflowRepo) removeBusinessFlowCollaborator(project string, userID int64) error {
	var flows []domain.BusinessFlow
	if err := r.db.Select("id", "admin_ids").Where("project_id = ? AND admin_ids IS NOT NULL", project).Find(&flows).Error; err != nil {
		return err
	}
	for _, flow := range flows {
		if !slices.Contains(flow.AdminIDs, userID) {
			continue
		}
		flow.AdminIDs = slices.DeleteFunc(flow.AdminIDs, func(id int64) bool { return id == userID })
		if err := r.db.Select("admin_ids").Updates(&flow).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *ProjectsRepo) BusinessSpaces() ([]domain.Project, error) {
	var rows []projectRow
	if err := r.DB.Order("name, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Project, 0, len(rows))
	for _, row := range rows {
		var space domain.Project
		if err := jsonUnmarshal(row.Payload, &space); err != nil {
			return nil, err
		}
		space.OwnerID = 0
		if row.OwnerUserID != nil {
			space.OwnerID = *row.OwnerUserID
		}
		out = append(out, space)
	}
	return out, nil
}

func (r *ProjectsRepo) CreateBusinessSpace(space domain.Project) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		scoped := ProjectsRepo{deps: &deps{DB: tx}}
		if err := scoped.PutProject(space); err != nil {
			return err
		}
		return tx.Create(&domain.BusinessAuditEvent{ProjectID: space.ID, ActorID: space.OwnerID, Target: space.ID, Action: "space.create"}).Error
	})
}

// GovernBusinessSpace applies each roster or lifecycle change under the project lock.
func (r *ProjectsRepo) GovernBusinessSpace(id string, event domain.BusinessAuditEvent, change func(*domain.Project) error) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.lockProjectInTx(tx, id); err != nil {
			return err
		}
		space, err := r.projectWithMembersInTx(tx, id)
		if err != nil {
			return err
		}
		if err := change(&space); err != nil {
			return err
		}
		scoped := ProjectsRepo{deps: &deps{DB: tx}}
		if err := scoped.PutProject(space); err != nil {
			return err
		}
		if event.Action == "space.member" && event.Detail == "" {
			userID, err := strconv.ParseInt(event.Target, 10, 64)
			if err != nil {
				return err
			}
			flows := &BusinessWorkflowRepo{db: tx}
			if err := flows.removeBusinessFlowCollaborator(id, userID); err != nil {
				return err
			}
		}
		event.ProjectID = id
		return tx.Create(&event).Error
	})
}

func (r *BusinessWorkflowRepo) ReassignBusinessApproval(id, decisionID, nodeID string, event domain.BusinessAuditEvent, check func(*BusinessWorkflowRepo, *domain.BusinessRun) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var run domain.BusinessRun
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&run, "id = ?", id).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&domain.BusinessDecision{}).Where("id = ?", decisionID).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return ErrBusinessRevision
		}
		if err := check(&BusinessWorkflowRepo{db: tx}, &run); err != nil {
			return err
		}
		if err := tx.Select("approval_assignees").Updates(&run).Error; err != nil {
			return err
		}
		event.CreatedAt = time.Now().UTC()
		if err := tx.Create(&event).Error; err != nil {
			return err
		}
		var release domain.BusinessRelease
		if err := tx.Select("flow_id", "number").Take(&release, "id = ?", run.ReleaseID).Error; err != nil {
			return err
		}
		if release.Number == 0 {
			return nil
		}
		if err := tx.Model(&domain.BusinessDelivery{}).Where("project_id = ? AND run_id = ? AND node_id = ? AND attempt = ? AND status = ? AND event IN ?", run.ProjectID, run.ID, nodeID, run.Attempt, "pending", []string{"approval.waiting", "approval.reassigned", "approval.overdue"}).
			Where("subscription_id IN (?)", tx.Table("business_subscriptions AS s").Select("s.id").
				Joins("JOIN business_notification_channels c ON c.id = s.channel_id").Where("c.kind IN ?", []string{"feishu_direct", "wecom_direct"})).
			Update("status", "skipped").Error; err != nil {
			return err
		}
		return enqueueBusinessDelivery(tx, run.ProjectID, release.FlowID, run.ID, nodeID, "approval.reassigned", fmt.Sprintf("assignment:%d", event.ID), run.Attempt, event.CreatedAt)
	})
}

// BusinessApprovalRuns returns every task with a waiting node in its current attempt.
func (r *BusinessWorkflowRepo) BusinessApprovalRuns(project string) ([]domain.BusinessRun, error) {
	rows := []domain.BusinessRun{}
	runID := businessEngineIDSQL(r.db, "b")
	err := r.db.Table("business_runs AS b").Select("b.*").
		Where("b.project_id = ? AND EXISTS (SELECT 1 FROM run_nodes AS n WHERE n.run_id = "+runID+" AND n.status = ?)",
			project, "waiting_approval").Order("b.created_at DESC, b.id DESC").Find(&rows).Error
	return rows, err
}

func businessEngineIDSQL(db *gorm.DB, table string) string {
	if db.Dialector.Name() == "mysql" {
		return "CONCAT('luma-', " + table + ".id, '-', " + table + ".attempt)"
	}
	return "('luma-' || " + table + ".id || '-' || " + table + ".attempt)"
}

func (r *BusinessWorkflowRepo) BusinessRunProgress(id string) (domain.Run, bool) {
	runs := RunsRepo{deps: &deps{DB: r.db}}
	return runs.RunProgress(id)
}
