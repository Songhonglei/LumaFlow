package repo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/business"
	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *BusinessOutboundRepo) BusinessSubscriptions(project string) ([]domain.BusinessSubscription, error) {
	items := []domain.BusinessSubscription{}
	err := r.DB.Where("project_id = ? AND deleted_at IS NULL", project).Order("created_at DESC").Find(&items).Error
	return items, err
}

func (r *BusinessOutboundRepo) BusinessSubscription(project, id string) (domain.BusinessSubscription, error) {
	var item domain.BusinessSubscription
	err := r.DB.Take(&item, "project_id = ? AND id = ? AND deleted_at IS NULL", project, id).Error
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
	if err := tx.Where("project_id = ? AND disabled = ? AND deleted_at IS NULL AND (flow_id = '' OR flow_id = ?)", project, false, flow).
		Where("NOT EXISTS (SELECT 1 FROM business_notification_channels ch WHERE ch.id = business_subscriptions.channel_id AND ch.deleted_at IS NOT NULL)").
		Find(&subscriptions).Error; err != nil {
		return err
	}
	for _, sub := range subscriptions {
		if !slices.Contains(sub.Events, event) {
			continue
		}
		recipients := []int64{0}
		if sub.ChannelID != "" && strings.HasPrefix(event, "approval.") {
			var ch domain.BusinessNotificationChannel
			err := tx.Select("kind").Where("id=?", sub.ChannelID).Take(&ch).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if business.DirectChannel(ch.Kind) {
				ids, err := approvalRecipients(tx, run, node, attempt)
				if err != nil {
					return err
				}
				recipients = ids
			}
		}
		for _, recipient := range recipients {
			key := sub.ID + ":" + eventKey
			if recipient != 0 {
				key += ":" + strconv.FormatInt(recipient, 10)
			}
			hash := sha256.Sum256([]byte(key))
			item := domain.BusinessDelivery{
				ID: hex.EncodeToString(hash[:]), RecipientID: recipient, SubscriptionID: sub.ID, ProjectID: project, FlowID: flow, RunID: run,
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
	err := r.DB.Omit("credential").Where("deleted_at IS NULL").Order("name, id").Find(&items).Error
	return items, err
}

func (r *BusinessOutboundRepo) BusinessNotificationChannel(id string) (domain.BusinessNotificationChannel, error) {
	var row domain.BusinessNotificationChannel
	err := r.DB.Take(&row, "id = ? AND deleted_at IS NULL", id).Error
	return row, err
}

var ErrBusinessChannelDuplicate = errors.New("平台已有同名通知渠道，请更换渠道名称。")
var ErrBusinessSubscriptionDuplicate = errors.New("通知设置刚刚发生变更，请重新检查后保存。")

type BusinessSubscriptionConflict struct {
	Name, Delivery bool
}

func (c BusinessSubscriptionConflict) Messages() map[string]string {
	messages := map[string]string{}
	if c.Name {
		messages["name"] = "当前空间已有同名通知，请更换名称。"
	}
	if c.Delivery {
		messages["delivery"] = "已存在投递条件相同的通知，请调整渠道、流程或通知事件。"
	}
	return messages
}

func (c BusinessSubscriptionConflict) Error() string {
	messages := c.Messages()
	return messages["name"] + messages["delivery"]
}

func notificationKey(parts ...string) *string {
	raw, _ := json.Marshal(parts)
	hash := sha256.Sum256(raw)
	key := hex.EncodeToString(hash[:])
	return &key
}

func channelNameDuplicate(db *gorm.DB, id, name string) (bool, error) {
	var count int64
	err := db.Model(&domain.BusinessNotificationChannel{}).
		Where("id <> ? AND deleted_at IS NULL AND LOWER(name) = ?", id, strings.ToLower(strings.TrimSpace(name))).Count(&count).Error
	return count > 0, err
}

func (r *BusinessOutboundRepo) BusinessChannelDuplicate(id, name string) (bool, error) {
	return channelNameDuplicate(r.DB, id, name)
}

func subscriptionDeliveryKey(item domain.BusinessSubscription) *string {
	events := slices.Clone(item.Events)
	slices.Sort(events)
	return notificationKey(item.ProjectID, item.ChannelID, item.Endpoint, item.FlowID, strings.Join(slices.Compact(events), ","))
}

func subscriptionDuplicate(db *gorm.DB, item domain.BusinessSubscription) (BusinessSubscriptionConflict, error) {
	var conflict BusinessSubscriptionConflict
	q := db.Model(&domain.BusinessSubscription{}).Where("project_id = ? AND id <> ? AND deleted_at IS NULL", item.ProjectID, item.ID)
	var count int64
	if name := strings.ToLower(strings.TrimSpace(item.Name)); name != "" {
		if err := q.Session(&gorm.Session{}).Where("LOWER(name) = ?", name).Count(&count).Error; err != nil {
			return conflict, err
		}
		conflict.Name = count > 0
	}
	if len(item.Events) == 0 || (item.ChannelID == "" && item.Endpoint == "") {
		return conflict, nil
	}
	key := *subscriptionDeliveryKey(item)
	if err := q.Session(&gorm.Session{}).Where("delivery_key = ?", key).Count(&count).Error; err != nil {
		return conflict, err
	}
	if count > 0 {
		conflict.Delivery = true
		return conflict, nil
	}
	// Older records have no key until their first edit.
	var existing []domain.BusinessSubscription
	err := q.Where("delivery_key IS NULL AND channel_id = ? AND endpoint = ? AND flow_id = ?", item.ChannelID, item.Endpoint, item.FlowID).Find(&existing).Error
	conflict.Delivery = slices.ContainsFunc(existing, func(row domain.BusinessSubscription) bool { return *subscriptionDeliveryKey(row) == key })
	return conflict, err
}

func (r *BusinessOutboundRepo) BusinessSubscriptionDuplicate(item domain.BusinessSubscription) (BusinessSubscriptionConflict, error) {
	return subscriptionDuplicate(r.DB, item)
}

func prepareBusinessSubscription(tx *gorm.DB, item *domain.BusinessSubscription) error {
	conflict, err := subscriptionDuplicate(tx, *item)
	if err != nil {
		return err
	}
	if conflict.Name || conflict.Delivery {
		return conflict
	}
	item.NameKey = notificationKey(item.ProjectID, strings.ToLower(item.Name))
	item.DeliveryKey = subscriptionDeliveryKey(*item)
	return nil
}

func (r *BusinessOutboundRepo) subscriptionWriteError(item domain.BusinessSubscription, err error) error {
	if !errors.Is(err, gorm.ErrDuplicatedKey) {
		return err
	}
	// The concurrent write is visible after the failed transaction rolls back.
	conflict, lookupErr := subscriptionDuplicate(r.DB, item)
	if lookupErr == nil && (conflict.Name || conflict.Delivery) {
		return conflict
	}
	return ErrBusinessSubscriptionDuplicate
}

func (r *BusinessOutboundRepo) SaveBusinessNotificationChannel(row *domain.BusinessNotificationChannel, cfg *business.ChannelCredential, create bool, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var previous domain.BusinessNotificationChannel
		if !create {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&previous, "id = ? AND deleted_at IS NULL", row.ID).Error; err != nil {
				return err
			}
			if previous.Kind != row.Kind {
				return ErrBusinessRevision
			}
		}
		duplicate, err := channelNameDuplicate(tx, row.ID, row.Name)
		if err != nil {
			return err
		}
		if duplicate {
			return ErrBusinessChannelDuplicate
		}
		row.NameKey = notificationKey(strings.ToLower(row.Name))
		row.Credential = previous.Credential
		row.CreatedAt = previous.CreatedAt
		row.Disabled = previous.Disabled
		if cfg != nil {
			raw, err := json.Marshal(cfg)
			if err != nil {
				return err
			}
			row.Credential, err = r.users.credentialKeyring().Seal(raw, businessChannelAAD(*row))
			if err != nil {
				return err
			}
		}
		if row.Credential == "" {
			return ErrCredentialKeyMissing
		}
		var saveErr error
		if create {
			saveErr = tx.Create(row).Error
		} else {
			saveErr = tx.Model(&previous).Select("name", "spaces", "credential", "name_key").Updates(row).Error
		}
		if saveErr != nil {
			if errors.Is(saveErr, gorm.ErrDuplicatedKey) {
				return ErrBusinessChannelDuplicate
			}
			return saveErr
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

func (r *BusinessOutboundRepo) SetBusinessNotificationChannelStatus(id string, disabled bool, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row domain.BusinessNotificationChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, "id = ? AND deleted_at IS NULL", id).Error; err != nil {
			return err
		}
		if row.Disabled == disabled {
			return nil
		}
		if err := tx.Model(&row).Update("disabled", disabled).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
}

func (r *BusinessOutboundRepo) DeleteBusinessNotificationChannel(id string, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row domain.BusinessNotificationChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, "id = ? AND deleted_at IS NULL", id).Error; err != nil {
			return err
		}
		if !row.Disabled {
			return ErrBusinessDeleteEnabled
		}
		if err := tx.Model(&row).Updates(map[string]any{"deleted_at": time.Now().UTC(), "name_key": nil}).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
}

func (r *BusinessOutboundRepo) CreateBusinessSubscriptionWithAudit(item *domain.BusinessSubscription, event domain.BusinessAuditEvent) error {
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := prepareBusinessSubscription(tx, item); err != nil {
			return err
		}
		if err := tx.Create(item).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
	return r.subscriptionWriteError(*item, err)
}

func (r *BusinessOutboundRepo) UpdateBusinessSubscription(item *domain.BusinessSubscription, event domain.BusinessAuditEvent) error {
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var previous domain.BusinessSubscription
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Take(&previous, "project_id = ? AND id = ? AND deleted_at IS NULL", item.ProjectID, item.ID).Error; err != nil {
			return err
		}
		if err := prepareBusinessSubscription(tx, item); err != nil {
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
		if err := tx.Model(&previous).Select("name", "channel_id", "endpoint", "key_id", "flow_id", "events", "route_version", "name_key", "delivery_key").Updates(item).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
	return r.subscriptionWriteError(*item, err)
}

func (r *BusinessOutboundRepo) SetBusinessSubscriptionStatusWithAudit(project, id string, disabled bool, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row domain.BusinessSubscription
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, "project_id = ? AND id = ? AND deleted_at IS NULL", project, id).Error; err != nil {
			return err
		}
		if row.Disabled == disabled {
			return nil
		}
		if err := tx.Model(&row).Update("disabled", disabled).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
}

func (r *BusinessOutboundRepo) DeleteBusinessSubscription(project, id string, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row domain.BusinessSubscription
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, "project_id = ? AND id = ? AND deleted_at IS NULL", project, id).Error; err != nil {
			return err
		}
		if !row.Disabled {
			return ErrBusinessDeleteEnabled
		}
		if err := tx.Model(&row).Updates(map[string]any{"deleted_at": time.Now().UTC(), "name_key": nil, "delivery_key": nil}).Error; err != nil {
			return err
		}
		if err := tx.Model(&domain.BusinessDelivery{}).Where("project_id = ? AND subscription_id = ? AND status = 'pending'", project, id).
			Updates(map[string]any{"status": "skipped", "last_error": "通知设置已删除"}).Error; err != nil {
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
	err := q.Select("d.*, "+businessDeliveryChannel+" AS destination_id, d.subscription_id AS subscription_ref, s.name AS subscription_name, ch.name AS channel_name, f.name AS flow_name, CASE WHEN d.route_version = s.route_version AND s.disabled = ? AND s.deleted_at IS NULL AND ("+businessDeliveryChannel+" = '' OR (ch.id IS NOT NULL AND ch.deleted_at IS NULL AND ch.disabled = 0)) AND d.status IN ('failed','unknown') THEN 1 ELSE 0 END AS can_retry", false).
		Order("d.created_at DESC,d.id DESC").Limit(size + 1).Find(&items).Error
	return items, err
}

// BusinessDeliveryChannels includes destinations previously used in the space.
func (r *BusinessOutboundRepo) BusinessDeliveryChannels(project string) ([]domain.BusinessNotificationChannel, error) {
	items := []domain.BusinessNotificationChannel{}
	fromHistory := r.DB.Table("business_deliveries").Select("channel_id").Where("project_id = ?", project)
	fromSettings := r.DB.Table("business_subscriptions").Select("channel_id").Where("project_id = ? AND deleted_at IS NULL", project)
	err := r.DB.Select("id", "name").Where("id IN (?) OR id IN (?)", fromHistory, fromSettings).Order("name,id").Find(&items).Error
	return items, err
}

func (r *BusinessOutboundRepo) BusinessAlertDeliveries(project, id string) ([]domain.BusinessDelivery, error) {
	items := []domain.BusinessDelivery{}
	err := r.DB.Where("project_id = ? AND alert_id = ?", project, id).Order("created_at DESC").Limit(50).Find(&items).Error
	return items, err
}

// A group subscription keeps one delivery per event. A direct channel gets
// one independently retryable message per seat, rechecked before sending.
func approvalRecipients(tx *gorm.DB, id, node string, attempt int) ([]int64, error) {
	var run domain.BusinessRun
	if err := tx.Select("id", "owner_id", "release_id", "approval_assignees").Take(&run, "id=? AND attempt=?", id, attempt).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var release domain.BusinessRelease
	if err := tx.Take(&release, "id=?", run.ReleaseID).Error; err != nil {
		return nil, err
	}
	for _, step := range release.ExecutionDefinition().Nodes {
		if step.ID != node || step.Type != "approval" {
			continue
		}
		if len(step.Assignees) == 0 {
			return []int64{0}, nil
		}
		return slices.DeleteFunc(step.Reviewers(run), func(uid int64) bool { return uid == run.OwnerID }), nil
	}
	return nil, nil
}
