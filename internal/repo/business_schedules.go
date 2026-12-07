package repo

import (
	"errors"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func (r *BusinessWorkflowRepo) BusinessSchedules(projectID string) ([]domain.BusinessSchedule, error) {
	schedules := []domain.BusinessSchedule{}
	err := r.db.Omit("input").Where("project_id = ?", projectID).Order("created_at DESC").Find(&schedules).Error
	return schedules, err
}

func (r *BusinessWorkflowRepo) CreateBusinessSchedule(schedule *domain.BusinessSchedule) error {
	return r.db.Create(schedule).Error
}

func (r *BusinessWorkflowRepo) BusinessSchedule(projectID, id string) (domain.BusinessSchedule, error) {
	var schedule domain.BusinessSchedule
	err := r.db.Omit("input").First(&schedule, "id = ? AND project_id = ?", id, projectID).Error
	return schedule, err
}

func (r *BusinessWorkflowRepo) SetBusinessScheduleEnabled(projectID, id string, enabled bool, next time.Time) error {
	return r.WithBusinessResources(projectID, func(tx *BusinessWorkflowRepo) error {
		saved, err := tx.BusinessSchedule(projectID, id)
		if err != nil {
			return err
		}
		if saved.Disabled != enabled {
			return nil
		}
		updates := map[string]any{"disabled": !enabled}
		if enabled {
			updates["next_at"] = next
		}
		return tx.db.Model(&saved).Updates(updates).Error
	})
}

func (r *BusinessWorkflowRepo) DueBusinessSchedules(now time.Time) ([]domain.BusinessSchedule, error) {
	var schedules []domain.BusinessSchedule
	err := r.db.Table("business_schedules AS schedule").Select("schedule.*").
		Joins("LEFT JOIN projects AS workspace ON workspace.id = schedule.project_id").
		Where("schedule.disabled = ? AND schedule.next_at <= ?", false, now).
		Where(activeBusinessWorkspace(r.db)).Order("schedule.next_at ASC, schedule.id ASC").Limit(16).Find(&schedules).Error
	return schedules, err
}

// activeBusinessWorkspace expects a projects table joined as workspace.
func activeBusinessWorkspace(db *gorm.DB) string {
	frozen := "CAST(JSON_EXTRACT(workspace.payload, '$.businessFrozen') AS TEXT)"
	if db.Dialector.Name() == "mysql" {
		frozen = "JSON_UNQUOTE(JSON_EXTRACT(workspace.payload, '$.businessFrozen'))"
	}
	return "JSON_EXTRACT(workspace.payload, '$.archivedAt') IS NULL AND COALESCE(" + frozen + ", '') NOT IN ('true', '1')"
}

// ClaimBusinessSchedule advances the occurrence and reserves its run in one
// transaction. A restart can dispatch the same reserved run without a new task.
func (r *BusinessWorkflowRepo) ClaimBusinessSchedule(schedule domain.BusinessSchedule, next time.Time, run domain.BusinessRun, definition domain.BusinessFlow, blocked string) (domain.BusinessRun, error) {
	var saved domain.BusinessRun
	err := r.WithBusinessResources(schedule.ProjectID, func(tx *BusinessWorkflowRepo) error {
		projects := ProjectsRepo{deps: &deps{DB: tx.db}}
		space, err := projects.projectWithMembersInTx(tx.db, schedule.ProjectID)
		if err != nil {
			return err
		}
		if space.BusinessFrozen || space.ArchivedAt != nil {
			return nil
		}
		query := tx.db.Model(&domain.BusinessSchedule{}).Where("id = ? AND disabled = ? AND next_at = ?", schedule.ID, false, schedule.NextAt)
		update := map[string]any{"last_at": schedule.NextAt, "next_at": next, "last_run_id": "", "last_error": blocked}
		if next.IsZero() {
			update["disabled"] = true
			delete(update, "next_at")
		}
		claimed := query.Updates(update)
		if claimed.Error != nil || claimed.RowsAffected == 0 || blocked != "" {
			return claimed.Error
		}
		saved, err = tx.reserveBusinessRun(run, definition)
		if errors.Is(err, ErrBusinessResource) {
			return tx.db.Model(&domain.BusinessSchedule{}).Where("id = ?", schedule.ID).
				Update("last_error", "流程资源不可用，本次未发起").Error
		}
		if err != nil {
			return err
		}
		return tx.db.Model(&domain.BusinessSchedule{}).Where("id = ?", schedule.ID).
			Update("last_run_id", saved.ID).Error
	})
	return saved, err
}
