package repo

import (
	"errors"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

var ErrBusinessWebhookDisabled = errors.New("Webhook 已停用")

func (r *BusinessWorkflowRepo) BusinessWebhooks(projectID string) ([]domain.BusinessWebhook, error) {
	hooks := []domain.BusinessWebhook{}
	err := r.db.Where("project_id = ?", projectID).Order("created_at DESC, id DESC").Find(&hooks).Error
	return hooks, err
}

func (r *BusinessWorkflowRepo) BusinessWebhook(id string) (domain.BusinessWebhook, error) {
	var hook domain.BusinessWebhook
	err := r.db.Take(&hook, "id = ?", id).Error
	return hook, err
}

func (r *BusinessWorkflowRepo) CreateBusinessWebhook(hook *domain.BusinessWebhook) error {
	return r.db.Create(hook).Error
}

func (r *BusinessWorkflowRepo) DisableBusinessWebhook(projectID, id string) error {
	return r.WithBusinessResources(projectID, func(resources *BusinessWorkflowRepo) error {
		hook, err := resources.BusinessWebhook(id)
		if err != nil {
			return err
		}
		if hook.ProjectID != projectID {
			return gorm.ErrRecordNotFound
		}
		if hook.Disabled {
			return nil
		}
		return resources.db.Model(&hook).Update("disabled", true).Error
	})
}
