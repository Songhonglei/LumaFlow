package repo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"agentflow/internal/business"
	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *BusinessOutboundRepo) BusinessSubscriptions(project string) ([]domain.BusinessSubscription, error) {
	items := []domain.BusinessSubscription{}
	err := r.DB.Where("project_id = ?", project).Order("created_at DESC").Find(&items).Error
	return items, err
}

func (r *BusinessOutboundRepo) BusinessSubscription(project, id string) (domain.BusinessSubscription, error) {
	var item domain.BusinessSubscription
	err := r.DB.Take(&item, "project_id = ? AND id = ?", project, id).Error
	return item, err
}

func (r *BusinessOutboundRepo) CreateBusinessSubscription(item *domain.BusinessSubscription) error {
	return r.DB.Create(item).Error
}

func (r *BusinessOutboundRepo) SetBusinessSubscriptionStatus(project, id string, disabled bool) error {
	return r.DB.Model(&domain.BusinessSubscription{}).
		Where("project_id = ? AND id = ?", project, id).Update("disabled", disabled).Error
}

func enqueueBusinessDelivery(tx *gorm.DB, project, flow, run, node, event, eventKey string, attempt int, at time.Time, alertID ...string) error {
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
			ChannelID: &sub.ChannelID, RouteVersion: sub.RouteVersion,
			NodeID: node, Event: event, Attempt: attempt, Status: "pending", DueAt: at, CreatedAt: at,
		}
		if len(alertID) > 0 {
			item.AlertID = alertID[0]
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&item).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *BusinessOutboundRepo) CreateBusinessTestDelivery(item domain.BusinessDelivery) error {
	return r.DB.Create(&item).Error
}

func (r *BusinessOutboundRepo) BusinessDeliveries(project, subscription string) ([]domain.BusinessDelivery, error) {
	items := []domain.BusinessDelivery{}
	err := r.DB.Where("project_id = ? AND subscription_id = ?", project, subscription).Order("created_at DESC").Limit(50).Find(&items).Error
	return items, err
}

func (r *BusinessOutboundRepo) DueBusinessDeliveries(now time.Time) ([]domain.BusinessDelivery, error) {
	var items []domain.BusinessDelivery
	err := r.DB.Table("business_deliveries AS d").Select("d.*").
		Joins("JOIN business_subscriptions AS s ON d.subscription_id = s.id AND d.project_id = s.project_id").
		Joins("JOIN projects AS workspace ON d.project_id = workspace.id").
		Where("d.status IN ? AND d.due_at <= ? AND s.disabled = ?", []string{"pending", "sending"}, now, false).
		Where(activeBusinessWorkspace(r.DB)).
		Order("d.due_at ASC").Limit(10).Find(&items).Error
	return items, err
}

func (r *BusinessOutboundRepo) ClaimBusinessDelivery(item domain.BusinessDelivery, now time.Time) (bool, error) {
	result := r.DB.Model(&domain.BusinessDelivery{}).
		Where("id = ? AND status = ? AND lease_version = ? AND due_at <= ?", item.ID, item.Status, item.LeaseVersion, now).
		Where("subscription_id IN (?)", r.DB.Table("business_subscriptions AS subscription").Select("subscription.id").
			Joins("JOIN projects AS workspace ON subscription.project_id = workspace.id").
			Where("subscription.disabled = ?", false).Where(activeBusinessWorkspace(r.DB))).
		Updates(map[string]any{"status": "sending", "tries": item.Tries + 1, "lease_version": item.LeaseVersion + 1, "due_at": now.Add(time.Minute)})
	return result.RowsAffected == 1, result.Error
}

func (r *BusinessOutboundRepo) FinishBusinessDelivery(item domain.BusinessDelivery, status string, code int, message string, due time.Time) error {
	return r.DB.Model(&domain.BusinessDelivery{}).Where("id = ? AND status = 'sending' AND lease_version = ?", item.ID, item.LeaseVersion+1).
		Updates(map[string]any{"status": status, "last_code": code, "last_error": message, "due_at": due}).Error
}

func (r *BusinessOutboundRepo) RetryBusinessDelivery(project, subscription, id string, now time.Time) error {
	result := r.DB.Model(&domain.BusinessDelivery{}).Where("project_id = ? AND subscription_id = ? AND id = ? AND status IN ('failed','unknown')", project, subscription, id).
		Where("route_version = (?)", r.DB.Model(&domain.BusinessSubscription{}).Select("route_version").
			Where("project_id = ? AND id = ? AND disabled = ?", project, subscription, false)).
		Updates(map[string]any{"status": "pending", "tries": 0, "due_at": now})
	if result.Error == nil && result.RowsAffected == 0 {
		return ErrBusinessRevision
	}
	return result.Error
}

func (r *BusinessOutboundRepo) BusinessNotificationChannels() ([]domain.BusinessNotificationChannel, error) {
	items := []domain.BusinessNotificationChannel{}
	err := r.DB.Omit("credential").Order("name, id").Find(&items).Error
	return items, err
}

func (r *BusinessOutboundRepo) BusinessNotificationChannel(id string) (domain.BusinessNotificationChannel, error) {
	var row domain.BusinessNotificationChannel
	err := r.DB.Take(&row, "id = ?", id).Error
	return row, err
}

func (r *BusinessOutboundRepo) SaveBusinessNotificationChannel(row domain.BusinessNotificationChannel, cfg *business.ChannelCredential, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var previous domain.BusinessNotificationChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&previous, "id = ?", row.ID).Error; err != nil && err != gorm.ErrRecordNotFound {
			return err
		}
		if previous.ID != "" && previous.Kind != row.Kind {
			return ErrBusinessRevision
		}
		row.Credential = previous.Credential
		row.CreatedAt = previous.CreatedAt
		if cfg != nil {
			raw, err := json.Marshal(cfg)
			if err != nil {
				return err
			}
			row.Credential, err = r.users.credentialKeyring().Seal(raw, businessChannelAAD(row))
			if err != nil {
				return err
			}
			// Bindings are scoped to the application's identity. A credential rotation
			// may change that identity, so administrators must revalidate its bindings.
			if err := tx.Delete(&domain.BusinessNotificationRecipient{}, "channel_id = ?", row.ID).Error; err != nil {
				return err
			}
		}
		if row.Credential == "" {
			return ErrCredentialKeyMissing
		}
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
}

func businessChannelAAD(row domain.BusinessNotificationChannel) string {
	return "luma-business-notification|" + row.ID + "|" + row.Kind
}

func (r *BusinessOutboundRepo) BusinessChannelCredential(row domain.BusinessNotificationChannel) (business.ChannelCredential, error) {
	var cfg business.ChannelCredential
	raw, err := r.users.credentialKeyring().Open(row.Credential, businessChannelAAD(row))
	if err == nil {
		err = json.Unmarshal(raw, &cfg)
	}
	return cfg, err
}

func (r *BusinessOutboundRepo) BusinessChannelRecipients(id string) ([]domain.BusinessNotificationRecipient, error) {
	items := []domain.BusinessNotificationRecipient{}
	err := r.DB.Where("channel_id = ?", id).Order("user_id").Find(&items).Error
	return items, err
}

func (r *BusinessOutboundRepo) BusinessChannelRecipient(id string, owner int64) (domain.BusinessNotificationRecipient, error) {
	var item domain.BusinessNotificationRecipient
	err := r.DB.Take(&item, "channel_id = ? AND user_id = ?", id, owner).Error
	return item, err
}

func (r *BusinessOutboundRepo) SaveBusinessChannelRecipient(channel domain.BusinessNotificationChannel, row domain.BusinessNotificationRecipient, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var live domain.BusinessNotificationChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&live, "id = ?", channel.ID).Error; err != nil {
			return err
		}
		if live.Credential != channel.Credential {
			return ErrBusinessRevision
		}
		if row.ExternalID == "" {
			if err := tx.Delete(&row).Error; err != nil {
				return err
			}
		} else {
			var other domain.BusinessNotificationRecipient
			if err := tx.Where("channel_id = ? AND external_id = ? AND user_id <> ?", row.ChannelID, row.ExternalID, row.UserID).Take(&other).Error; err == nil {
				return ErrBusinessRevision
			} else if err != gorm.ErrRecordNotFound {
				return err
			}
			if err := tx.Save(&row).Error; err != nil {
				return err
			}
		}
		return tx.Create(&event).Error
	})
}

func (r *BusinessOutboundRepo) CreateBusinessSubscriptionWithAudit(item *domain.BusinessSubscription, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(item).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
}

func (r *BusinessOutboundRepo) UpdateBusinessSubscription(item *domain.BusinessSubscription, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var previous domain.BusinessSubscription
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Take(&previous, "project_id = ? AND id = ?", item.ProjectID, item.ID).Error; err != nil {
			return err
		}
		item.Disabled, item.CreatedAt, item.RouteVersion = previous.Disabled, previous.CreatedAt, previous.RouteVersion
		if item.ChannelID != previous.ChannelID || item.Endpoint != previous.Endpoint || item.KeyID != previous.KeyID {
			// Older deliveries have no channel snapshot until their route first changes.
			if err := tx.Model(&domain.BusinessDelivery{}).Where("project_id = ? AND subscription_id = ? AND channel_id IS NULL", item.ProjectID, item.ID).
				Update("channel_id", previous.ChannelID).Error; err != nil {
				return err
			}
			item.RouteVersion++
		}
		if err := tx.Model(&previous).Select("name", "channel_id", "endpoint", "key_id", "flow_id", "events", "route_version").Updates(item).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
}

func (r *BusinessOutboundRepo) SetBusinessSubscriptionStatusWithAudit(project, id string, disabled bool, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&domain.BusinessSubscription{}).Where("project_id = ? AND id = ?", project, id).Update("disabled", disabled).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
}

type BusinessDeliveryQuery struct {
	Project, Subscription, Channel, FlowName, Status, Event, Before string
	From, Until                                                     time.Time
	PageSize                                                        int
}

type BusinessDeliveryOverview struct {
	domain.BusinessDelivery
	DestinationID    string `json:"channelId,omitempty"`
	SubscriptionRef  string `json:"subscriptionId"`
	ChannelName      string `json:"channelName,omitempty"`
	SubscriptionName string `json:"subscriptionName"`
	FlowName         string `json:"flowName,omitempty"`
	CanRetry         bool   `json:"canRetry"`
}

const businessDeliveryChannel = "COALESCE(d.channel_id,s.channel_id,'')"

func (r *BusinessOutboundRepo) BusinessDeliveryPage(filter BusinessDeliveryQuery) ([]BusinessDeliveryOverview, error) {
	items := []BusinessDeliveryOverview{}
	q := r.DB.Table("business_deliveries AS d").Where("d.project_id = ?", filter.Project)
	if filter.Subscription != "" {
		q = q.Where("d.subscription_id = ?", filter.Subscription)
	}
	if filter.Before != "" {
		var cursor domain.BusinessDelivery
		if err := q.Session(&gorm.Session{}).Select("d.id", "d.created_at").Take(&cursor, "d.id = ?", filter.Before).Error; err != nil {
			return nil, err
		}
		q = q.Where("(d.created_at < ? OR (d.created_at = ? AND d.id < ?))", cursor.CreatedAt, cursor.CreatedAt, cursor.ID)
	}
	q = q.Joins("JOIN business_subscriptions s ON s.id = d.subscription_id AND s.project_id = d.project_id").
		Joins("LEFT JOIN business_flows f ON f.id = d.flow_id AND f.project_id = d.project_id").
		Joins("LEFT JOIN business_notification_channels ch ON ch.id = " + businessDeliveryChannel)
	if filter.Channel == "webhook" {
		q = q.Where(businessDeliveryChannel + " = ''")
	} else if filter.Channel != "" {
		q = q.Where(businessDeliveryChannel+" = ?", filter.Channel)
	}
	if filter.FlowName != "" {
		name := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(filter.FlowName))
		q = q.Where("LOWER(f.name) LIKE ? ESCAPE '!'", "%"+name+"%")
	}
	if filter.Status != "" {
		q = q.Where("d.status = ?", filter.Status)
	}
	if filter.Event != "" {
		q = q.Where("d.event = ?", filter.Event)
	}
	if !filter.From.IsZero() {
		q = q.Where("d.created_at >= ?", filter.From)
	}
	if !filter.Until.IsZero() {
		q = q.Where("d.created_at < ?", filter.Until)
	}
	size := filter.PageSize
	if size < 1 || size > 100 {
		size = 30
	}
	err := q.Select("d.*, "+businessDeliveryChannel+" AS destination_id, d.subscription_id AS subscription_ref, s.name AS subscription_name, ch.name AS channel_name, f.name AS flow_name, CASE WHEN d.route_version = s.route_version AND s.disabled = ? AND d.status IN ('failed','unknown') THEN 1 ELSE 0 END AS can_retry", false).
		Order("d.created_at DESC,d.id DESC").Limit(size + 1).Find(&items).Error
	return items, err
}

// BusinessDeliveryChannels includes destinations previously used in the space.
func (r *BusinessOutboundRepo) BusinessDeliveryChannels(project string) ([]domain.BusinessNotificationChannel, error) {
	items := []domain.BusinessNotificationChannel{}
	fromHistory := r.DB.Table("business_deliveries").Select("channel_id").Where("project_id = ?", project)
	fromSettings := r.DB.Table("business_subscriptions").Select("channel_id").Where("project_id = ?", project)
	err := r.DB.Select("id", "name").Where("id IN (?) OR id IN (?)", fromHistory, fromSettings).Order("name,id").Find(&items).Error
	return items, err
}

func (r *BusinessOutboundRepo) BusinessAlertDeliveries(project, id string) ([]domain.BusinessDelivery, error) {
	items := []domain.BusinessDelivery{}
	err := r.DB.Where("project_id = ? AND alert_id = ?", project, id).Order("created_at DESC").Limit(50).Find(&items).Error
	return items, err
}
