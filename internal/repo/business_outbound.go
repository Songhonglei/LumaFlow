package repo

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *BusinessWorkflowRepo) BusinessSubscriptions(project string) ([]domain.BusinessSubscription, error) {
	items := []domain.BusinessSubscription{}
	err := r.db.Where("project_id = ?", project).Order("created_at DESC").Find(&items).Error
	return items, err
}

func (r *BusinessWorkflowRepo) BusinessSubscription(project, id string) (domain.BusinessSubscription, error) {
	var item domain.BusinessSubscription
	err := r.db.Take(&item, "project_id = ? AND id = ?", project, id).Error
	return item, err
}

func (r *BusinessWorkflowRepo) CreateBusinessSubscription(item *domain.BusinessSubscription) error {
	return r.db.Create(item).Error
}

func (r *BusinessWorkflowRepo) SetBusinessSubscriptionStatus(project, id string, disabled bool) error {
	return r.db.Model(&domain.BusinessSubscription{}).
		Where("project_id = ? AND id = ?", project, id).Update("disabled", disabled).Error
}

func enqueueBusinessDelivery(tx *gorm.DB, project, flow, run, node, event, eventKey string, attempt int, at time.Time) error {
	var subscriptions []domain.BusinessSubscription
	if err := tx.Where("project_id = ? AND disabled = ? AND (flow_id = '' OR flow_id = ?)", project, false, flow).Find(&subscriptions).Error; err != nil {
		return err
	}
	for _, sub := range subscriptions {
		if !slices.Contains(sub.Events, event) {
			continue
		}
		hash := sha256.Sum256([]byte(sub.ID + ":" + eventKey))
		item := domain.BusinessDelivery{
			ID: hex.EncodeToString(hash[:]), SubscriptionID: sub.ID, ProjectID: project, FlowID: flow, RunID: run,
			NodeID: node, Event: event, Attempt: attempt, Status: "pending", DueAt: at, CreatedAt: at,
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&item).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *BusinessWorkflowRepo) CreateBusinessTestDelivery(item domain.BusinessDelivery) error {
	return r.db.Create(&item).Error
}

func (r *BusinessWorkflowRepo) BusinessDeliveries(project, subscription string) ([]domain.BusinessDelivery, error) {
	items := []domain.BusinessDelivery{}
	err := r.db.Where("project_id = ? AND subscription_id = ?", project, subscription).Order("created_at DESC").Limit(50).Find(&items).Error
	return items, err
}

func (r *BusinessWorkflowRepo) DueBusinessDeliveries(now time.Time) ([]domain.BusinessDelivery, error) {
	var items []domain.BusinessDelivery
	err := r.db.Table("business_deliveries AS d").Select("d.*").
		Joins("JOIN business_subscriptions AS s ON d.subscription_id = s.id AND d.project_id = s.project_id").
		Joins("JOIN projects AS workspace ON d.project_id = workspace.id").
		Where("d.status IN ? AND d.due_at <= ? AND s.disabled = ?", []string{"pending", "sending"}, now, false).
		Where(r.activeBusinessWorkspace()).
		Order("d.due_at ASC").Limit(10).Find(&items).Error
	return items, err
}

func (r *BusinessWorkflowRepo) ClaimBusinessDelivery(item domain.BusinessDelivery, now time.Time) (bool, error) {
	result := r.db.Model(&domain.BusinessDelivery{}).
		Where("id = ? AND status = ? AND tries = ? AND due_at <= ?", item.ID, item.Status, item.Tries, now).
		Where("subscription_id IN (?)", r.db.Table("business_subscriptions AS subscription").Select("subscription.id").
			Joins("JOIN projects AS workspace ON subscription.project_id = workspace.id").
			Where("subscription.disabled = ?", false).Where(r.activeBusinessWorkspace())).
		Updates(map[string]any{"status": "sending", "tries": item.Tries + 1, "due_at": now.Add(time.Minute)})
	return result.RowsAffected == 1, result.Error
}

func (r *BusinessWorkflowRepo) FinishBusinessDelivery(item domain.BusinessDelivery, status string, code int, message string, due time.Time) error {
	return r.db.Model(&domain.BusinessDelivery{}).Where("id = ? AND status = 'sending' AND tries = ?", item.ID, item.Tries+1).
		Updates(map[string]any{"status": status, "last_code": code, "last_error": message, "due_at": due}).Error
}

func (r *BusinessWorkflowRepo) RetryBusinessDelivery(project, subscription, id string, now time.Time) error {
	result := r.db.Model(&domain.BusinessDelivery{}).Where("project_id = ? AND subscription_id = ? AND id = ? AND status = 'failed'", project, subscription, id).
		Updates(map[string]any{"status": "pending", "tries": 0, "due_at": now})
	if result.Error == nil && result.RowsAffected == 0 {
		return ErrBusinessRevision
	}
	return result.Error
}
