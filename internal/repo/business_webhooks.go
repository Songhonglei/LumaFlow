package repo

import (
	"errors"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

var ErrBusinessWebhookDisabled = errors.New("Webhook 已停用")
var ErrBusinessWebhookKey = errors.New("Webhook 密钥无效")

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

func (r *BusinessWorkflowRepo) SetBusinessWebhookKey(projectID, id string, revision int, hash, hint string) (domain.BusinessWebhook, error) {
	var hook domain.BusinessWebhook
	err := r.WithBusinessResources(projectID, func(resources *BusinessWorkflowRepo) error {
		var err error
		hook, err = resources.BusinessWebhook(id)
		if err != nil {
			return err
		}
		if hook.ProjectID != projectID {
			return gorm.ErrRecordNotFound
		}
		if hook.Disabled {
			return ErrBusinessWebhookDisabled
		}
		if hook.KeyRevision != revision || (hook.SecretHash == "") == (hash == "") {
			return ErrBusinessRevision
		}
		hook.SecretHash, hook.KeyHint = hash, hint
		hook.KeyRevision++
		return resources.db.Model(&hook).Updates(map[string]any{
			"secret_hash": hook.SecretHash, "key_hint": hook.KeyHint, "key_revision": hook.KeyRevision,
		}).Error
	})
	return hook, err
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
