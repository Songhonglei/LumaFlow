package repo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BusinessMonitorRepo struct{ *deps }

type monitorCandidate struct {
	domain.BusinessMonitorAlert
	EngineID   string
	NodeStatus string
	Payload    []byte
}

type monitorRuleKey struct{ Space, Flow, Kind string }

func monitorThreshold(rules map[monitorRuleKey]domain.BusinessMonitorRule, item domain.BusinessMonitorAlert) domain.BusinessMonitorRule {
	for _, key := range []monitorRuleKey{{item.ProjectID, item.FlowID, item.Kind}, {item.ProjectID, "", item.Kind}, {"", "", item.Kind}} {
		if rule, ok := rules[key]; ok {
			return rule
		}
	}
	return domain.BusinessMonitorRule{}
}

var ErrBusinessRuleDuplicate = errors.New("相同空间已配置此规则，可在列表中编辑或停用后删除")
var ErrBusinessDeleteEnabled = errors.New("请先停用后再删除")

func monitorRuleScope(db *gorm.DB, rule domain.BusinessMonitorRule) *gorm.DB {
	return db.Where("space_id = ? AND flow_id = ? AND kind = ?", rule.SpaceID, rule.FlowID, rule.Kind)
}

func sameMonitorRule(a, b domain.BusinessMonitorRule) bool {
	return a.SpaceID == b.SpaceID && a.FlowID == b.FlowID && a.Kind == b.Kind
}

func monitorRule(db *gorm.DB, key domain.BusinessMonitorRule) (domain.BusinessMonitorRule, error) {
	var row domain.BusinessMonitorRule
	err := monitorRuleScope(db, key).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) && key.SpaceID == "" && key.FlowID == "" {
		for _, rule := range domain.DefaultBusinessMonitorRules() {
			if rule.Kind == key.Kind {
				return rule, nil
			}
		}
	}
	if err == nil && row.DeletedAt != nil {
		return row, gorm.ErrRecordNotFound
	}
	return row, err
}

func (r *BusinessMonitorRepo) monitorDefaults() ([]domain.BusinessMonitorRule, error) {
	var stored []domain.BusinessMonitorRule
	if err := r.DB.Where("space_id = '' AND flow_id = ''").Find(&stored).Error; err != nil {
		return nil, err
	}
	defaults := domain.DefaultBusinessMonitorRules()
	for i, rule := range defaults {
		for _, row := range stored {
			if row.Kind == rule.Kind {
				defaults[i] = row
				break
			}
		}
	}
	return defaults, nil
}

func (r *BusinessMonitorRepo) BusinessMonitorRules(space string, platform bool) ([]domain.BusinessMonitorRule, error) {
	defaults, err := r.monitorDefaults()
	if err != nil {
		return nil, err
	}
	active := slices.DeleteFunc(defaults, func(rule domain.BusinessMonitorRule) bool { return rule.DeletedAt != nil })
	q := r.DB.Where("space_id <> '' AND deleted_at IS NULL").Order("space_id, flow_id, kind")
	if !platform {
		q = q.Where("space_id = ?", space)
	}
	var rows []domain.BusinessMonitorRule
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return append(active, rows...), nil
}

// BusinessMonitorRulePage places the effective platform defaults before overrides.
func (r *BusinessMonitorRepo) BusinessMonitorRulePage(page, limit int) ([]domain.BusinessMonitorRule, []domain.BusinessMonitorRule, bool, error) {
	defaults, err := r.monitorDefaults()
	if err != nil {
		return nil, nil, false, err
	}
	active := slices.DeleteFunc(slices.Clone(defaults), func(rule domain.BusinessMonitorRule) bool { return rule.DeletedAt != nil })
	builtIn := domain.DefaultBusinessMonitorRules()
	for i := range defaults {
		if defaults[i].DeletedAt != nil {
			defaults[i] = builtIn[i]
		}
	}
	offset := (page - 1) * limit
	rows := []domain.BusinessMonitorRule{}
	if offset < len(active) {
		rows = append(rows, active[offset:]...)
	}
	offset = max(offset-len(active), 0)
	var overrides []domain.BusinessMonitorRule
	if err := r.DB.Where("space_id <> '' AND deleted_at IS NULL").Order("space_id, flow_id, kind").
		Offset(offset).Limit(limit + 1 - len(rows)).Find(&overrides).Error; err != nil {
		return nil, nil, false, err
	}
	rows = append(rows, overrides...)
	return rows[:min(limit, len(rows))], defaults, len(rows) > limit, nil
}

func monitorRuleDuplicate(db *gorm.DB, rule domain.BusinessMonitorRule, previous *domain.BusinessMonitorRule) (bool, error) {
	if rule.SpaceID == "" {
		if previous != nil && sameMonitorRule(rule, *previous) {
			return false, nil
		}
		_, err := monitorRule(db, rule)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return err == nil, err
	}
	q := db.Model(&domain.BusinessMonitorRule{}).Where("space_id = ? AND kind = ? AND deleted_at IS NULL", rule.SpaceID, rule.Kind)
	if previous != nil {
		q = q.Where("NOT (space_id = ? AND kind = ? AND flow_id = ?)", previous.SpaceID, previous.Kind, previous.FlowID)
	}
	var count int64
	err := q.Count(&count).Error
	return count > 0, err
}

func (r *BusinessMonitorRepo) BusinessMonitorRuleDuplicate(rule domain.BusinessMonitorRule, previous *domain.BusinessMonitorRule) (bool, error) {
	return monitorRuleDuplicate(r.DB, rule, previous)
}

func persistMonitorRule(tx *gorm.DB, rule domain.BusinessMonitorRule, replaceActive bool) error {
	updates := map[string]any{"minutes": rule.Minutes, "enabled": rule.Enabled, "deleted_at": rule.DeletedAt, "scope_key": rule.ScopeKey}
	if !replaceActive {
		if err := tx.Create(&rule).Error; !errors.Is(err, gorm.ErrDuplicatedKey) {
			return err
		}
		// A deleted rule keeps its primary key. Only that tombstone can be reused.
		result := monitorRuleScope(tx.Model(&domain.BusinessMonitorRule{}), rule).Where("deleted_at IS NOT NULL").Updates(updates)
		if result.Error != nil && !errors.Is(result.Error, gorm.ErrDuplicatedKey) {
			return result.Error
		}
		if result.RowsAffected == 0 || result.Error != nil {
			return ErrBusinessRuleDuplicate
		}
		return nil
	}
	var stored domain.BusinessMonitorRule
	err := monitorRuleScope(tx.Clauses(clause.Locking{Strength: "UPDATE"}), rule).Take(&stored).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		err = tx.Create(&rule).Error
	case err == nil:
		err = monitorRuleScope(tx.Model(&domain.BusinessMonitorRule{}), rule).Updates(updates).Error
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrBusinessRuleDuplicate
	}
	return err
}

func (r *BusinessMonitorRepo) SaveBusinessMonitorRule(rule domain.BusinessMonitorRule, previous *domain.BusinessMonitorRule, event domain.BusinessAuditEvent) (domain.BusinessMonitorRule, error) {
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var old domain.BusinessMonitorRule
		if previous != nil {
			var err error
			old, err = monitorRule(tx.Clauses(clause.Locking{Strength: "UPDATE"}), *previous)
			if err != nil {
				return err
			}
			rule.Enabled = old.Enabled
		}
		duplicate, err := monitorRuleDuplicate(tx, rule, previous)
		if err != nil {
			return err
		}
		if duplicate {
			return ErrBusinessRuleDuplicate
		}
		if previous != nil && !sameMonitorRule(rule, old) {
			now := time.Now().UTC()
			old.Enabled, old.DeletedAt, old.ScopeKey = false, &now, nil
			if err := persistMonitorRule(tx, old, true); err != nil {
				return err
			}
		}
		key := rule.SpaceID + ":" + rule.Kind
		rule.ScopeKey = &key
		if err := persistMonitorRule(tx, rule, previous != nil && sameMonitorRule(rule, old)); err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
	return rule, err
}

func (r *BusinessMonitorRepo) CreateBusinessMonitorRule(rule domain.BusinessMonitorRule, event domain.BusinessAuditEvent) error {
	_, err := r.SaveBusinessMonitorRule(rule, nil, event)
	return err
}

func (r *BusinessMonitorRepo) ChangeBusinessMonitorRuleStatus(key domain.BusinessMonitorRule, enabled *bool, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		rule, err := monitorRule(tx.Clauses(clause.Locking{Strength: "UPDATE"}), key)
		if err != nil {
			return err
		}
		if enabled == nil {
			if rule.Enabled {
				return ErrBusinessDeleteEnabled
			}
			now := time.Now().UTC()
			rule.DeletedAt, rule.ScopeKey = &now, nil
		} else {
			rule.Enabled = *enabled
		}
		if err := persistMonitorRule(tx, rule, true); err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
}

func (r *BusinessMonitorRepo) BusinessMonitorStatus() (domain.BusinessMonitorScan, error) {
	var result domain.BusinessMonitorScan
	err := r.DB.Take(&result, "id = ?", "scan").Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return result, err
}

type BusinessMonitorQuery struct {
	SpaceID, FlowID, FlowName, Kind, Severity, Status, After string
	From, Until                                              time.Time
}

func (r *BusinessMonitorRepo) BusinessMonitorAlerts(query BusinessMonitorQuery) ([]domain.BusinessMonitorAlert, error) {
	rows := []domain.BusinessMonitorAlert{}
	q := r.DB.Model(&domain.BusinessMonitorAlert{})
	for _, filter := range []struct{ Column, Value string }{
		{"project_id", query.SpaceID}, {"flow_id", query.FlowID}, {"severity", query.Severity},
	} {
		if filter.Value != "" {
			q = q.Where(filter.Column+" = ?", filter.Value)
		}
	}
	if query.Kind == "runtime" {
		q = q.Where("kind <> ?", domain.MonitorIdle)
	} else if query.Kind != "" {
		q = q.Where("kind = ?", query.Kind)
	}
	if query.FlowName != "" {
		q = q.Where("LOWER(flow_name) LIKE ?", "%"+strings.ToLower(query.FlowName)+"%")
	}
	switch query.Status {
	case "all":
	case "resolved", "closed", "acknowledged":
		q = q.Where("status = ?", query.Status)
	default:
		q = q.Where("status = ?", "open")
	}
	if query.After != "" {
		q = q.Where("id > ?", query.After)
	}
	if !query.From.IsZero() {
		q = q.Where("opened_at >= ?", query.From)
	}
	if !query.Until.IsZero() {
		q = q.Where("opened_at < ?", query.Until)
	}
	err := q.Order("id").Limit(51).Find(&rows).Error
	return rows, err
}

func (r *BusinessMonitorRepo) BusinessMonitorAlert(space, id string) (domain.BusinessMonitorAlert, error) {
	var item domain.BusinessMonitorAlert
	q := r.DB.Where("id = ?", id)
	if space != "" {
		q = q.Where("project_id = ?", space)
	}
	err := q.Take(&item).Error
	return item, err
}

func (r *BusinessMonitorRepo) HandleBusinessMonitorAlert(space, id, action, note string, snooze time.Duration, event domain.BusinessAuditEvent) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row domain.BusinessMonitorAlert
		q := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id)
		if space != "" {
			q = q.Where("project_id = ?", space)
		}
		if err := q.Take(&row).Error; err != nil {
			return err
		}
		if row.Status == "resolved" || row.Status == "closed" {
			return ErrBusinessRevision
		}
		now := time.Now().UTC()
		row.HandledBy, row.Note = event.ActorID, note
		switch action {
		case "acknowledge":
			row.Status = "acknowledged"
		case "snooze":
			resume := now.Add(snooze)
			row.SnoozedUntil = &resume
		case "resolve":
			row.Status = "closed"
			row.RecoveredAt = nil
			row.SnoozedUntil = nil
		default:
			return ErrBusinessRevision
		}
		event.ProjectID = row.ProjectID
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
}

func enqueueMonitorDelivery(tx *gorm.DB, item domain.BusinessMonitorAlert, event string, now time.Time) error {
	key := fmt.Sprintf("%s:%s:%d", event, item.ID, now.UnixMicro())
	return enqueueBusinessDelivery(tx, item.ProjectID, item.FlowID, item.RunID, item.NodeID, event, key, item.RunAttempt, now, item.ID)
}

func (r *BusinessMonitorRepo) ScanBusinessMonitor(now time.Time) error {
	now = now.UTC().Truncate(time.Millisecond)
	state := domain.BusinessMonitorScan{ID: "scan"}
	// Lock a single database row across the scan. This serializes replicas and
	// keeps alert transitions together with their corresponding delivery rows.
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&state).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&state, "id = ?", "scan").Error; err != nil {
			return err
		}
		if state.LastAt != nil && now.Sub(*state.LastAt) < 5*time.Minute {
			return nil
		}
		scan := &BusinessMonitorRepo{deps: &deps{DB: tx}}
		rows, err := scan.BusinessMonitorRules("", true)
		if err != nil {
			return err
		}
		rules := map[monitorRuleKey]domain.BusinessMonitorRule{}
		for _, rule := range rows {
			rules[monitorRuleKey{rule.SpaceID, rule.FlowID, rule.Kind}] = rule
		}
		if err := scan.scanMonitorNodes(rules, now); err != nil {
			return err
		}
		if err := scan.scanMonitorDecisions(rules, now); err != nil {
			return err
		}
		idle := state.IdleAt == nil || now.Sub(*state.IdleAt) >= 24*time.Hour
		if idle {
			if err := scan.scanMonitorIdle(rules, now); err != nil {
				return err
			}
			state.IdleAt = &now
		}
		if err := scan.recoverMonitorAlerts(now, idle); err != nil {
			return err
		}
		state.LastAt, state.FailedAt = &now, nil
		return tx.Save(&state).Error
	})
	if err != nil {
		_ = r.DB.Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns([]string{"failed_at"})}).
			Create(&domain.BusinessMonitorScan{ID: "scan", FailedAt: &now}).Error
	}
	return err
}

func (r *BusinessMonitorRepo) scanMonitorNodes(rules map[monitorRuleKey]domain.BusinessMonitorRule, now time.Time) error {
	beforeRun, beforeNode := "", ""
	for {
		batch := []monitorCandidate{}
		err := r.DB.Table("run_nodes AS n").
			Select("b.id AS run_id, b.project_id, b.attempt AS run_attempt, n.attempt AS node_attempt, n.node_id, n.run_id AS engine_id, n.status AS node_status, n.payload, v.flow_id, f.name AS flow_name, f.owner_id AS assignee_id").
			Joins("JOIN runs e ON e.id = n.run_id").
			Joins("JOIN business_runs b ON n.run_id = "+businessEngineIDSQL(r.DB, "b")).
			Joins("JOIN business_releases v ON v.id = b.release_id").
			Joins("JOIN business_flows f ON f.id = v.flow_id").
			Joins("JOIN projects workspace ON workspace.id = b.project_id").
			Where("v.number > 0 AND e.cancel_requested = ? AND e.pause_requested = ?", false, false).
			Where("e.status IN ? AND n.status IN ?", []string{"running", "waiting"}, []string{"running", "waiting_approval"}).
			Where(activeBusinessWorkspace(r.DB)).
			Where("(n.run_id > ? OR (n.run_id = ? AND n.node_id > ?))", beforeRun, beforeRun, beforeNode).
			Order("n.run_id,n.node_id").Limit(100).Find(&batch).Error
		if err != nil {
			return err
		}
		for _, candidate := range batch {
			if err := r.evaluateMonitorNode(candidate, rules, now); err != nil {
				return err
			}
		}
		if len(batch) < 100 {
			return nil
		}
		last := batch[len(batch)-1]
		beforeRun, beforeNode = last.EngineID, last.NodeID
	}
}

func (r *BusinessMonitorRepo) evaluateMonitorNode(candidate monitorCandidate, rules map[monitorRuleKey]domain.BusinessMonitorRule, now time.Time) error {
	var node domain.NodeRun
	if err := json.Unmarshal(candidate.Payload, &node); err != nil {
		return err
	}
	item := candidate.BusinessMonitorAlert
	item.ObservedSince = node.StartedAt
	item.Kind, item.Severity = domain.MonitorStalled, "high"
	eventTypes := []string{"node.started", "node.passed"}
	if candidate.NodeStatus == "waiting_approval" {
		item.Kind, item.Severity = domain.MonitorApprovalOverdue, "medium"
		eventTypes = []string{"gate.waiting"}
	}
	var hit runEventRow
	err := r.DB.Select("ts").Where("run_id = ? AND node_id = ? AND type IN ?", candidate.EngineID, item.NodeID, eventTypes).Order("seq DESC").Take(&hit).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if hit.Ts != nil && hit.Ts.After(item.ObservedSince) {
		item.ObservedSince = *hit.Ts
	}
	if !monitorPastDue(item, rules, now) {
		return nil
	}
	var run domain.BusinessRun
	if err := r.DB.Select("id", "attempt", "release_id", "approval_assignees").Take(&run, "id = ?", item.RunID).Error; err != nil {
		return err
	}
	var release domain.BusinessRelease
	if err := r.DB.Take(&release, "id = ?", run.ReleaseID).Error; err != nil {
		return err
	}
	for _, entry := range release.ExecutionDefinition().Nodes {
		if entry.ID != item.NodeID {
			continue
		}
		item.NodeName = entry.Name
		if item.Kind == domain.MonitorApprovalOverdue {
			if entry.Type != "approval" {
				return nil
			}
			var decisions []domain.BusinessDecision
			if err := r.DB.Where("run_id=? AND node_id=? AND attempt=?", item.RunID, item.NodeID, item.RunAttempt).Find(&decisions).Error; err != nil {
				return err
			}
			pending := run.PendingReviewers(entry, item.NodeAttempt, decisions)
			if len(pending) == 0 {
				return nil
			}
			item.AssigneeID = pending[0]
			var handoff domain.BusinessAuditEvent
			err := r.DB.Where("target = ? AND action = ? AND detail LIKE ?", item.RunID, "task.assignment", item.NodeID+"：%").
				Order("id DESC").Take(&handoff).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if handoff.CreatedAt.After(item.ObservedSince) {
				item.ObservedSince = handoff.CreatedAt
			}

		}
		break
	}
	return r.observeMonitorAlert(item, rules, now)
}

func (r *BusinessMonitorRepo) scanMonitorDecisions(rules map[monitorRuleKey]domain.BusinessMonitorRule, now time.Time) error {
	cursor := ""
	for {
		type delayed struct {
			DecisionID string
			domain.BusinessMonitorAlert
		}
		batch := []delayed{}
		err := r.DB.Table("business_decisions AS d").
			Select("d.id AS decision_id, d.run_id, d.node_id, d.attempt AS run_attempt, d.created_at AS observed_since, d.actor_id AS assignee_id, b.project_id, v.flow_id, f.name AS flow_name").
			Joins("JOIN business_runs b ON b.id = d.run_id AND b.attempt = d.attempt").
			Joins("JOIN business_releases v ON v.id = b.release_id").
			Joins("JOIN business_flows f ON f.id = v.flow_id").
			Joins("JOIN projects workspace ON workspace.id = b.project_id").
			Where("v.number > 0 AND d.applied = ? AND d.id > ?", false, cursor).Where(activeBusinessWorkspace(r.DB)).
			Order("d.id").Limit(100).Find(&batch).Error
		if err != nil {
			return err
		}
		for _, candidate := range batch {
			item := candidate.BusinessMonitorAlert
			item.Kind, item.Severity = domain.MonitorApprovalApply, "high"
			if err := r.observeMonitorAlert(item, rules, now); err != nil {
				return err
			}
		}
		if len(batch) < 100 {
			return nil
		}
		cursor = batch[len(batch)-1].DecisionID
	}
}

func (r *BusinessMonitorRepo) scanMonitorIdle(rules map[monitorRuleKey]domain.BusinessMonitorRule, now time.Time) error {
	cursor := ""
	for {
		type idle struct {
			domain.BusinessMonitorAlert
			PublishedAt time.Time
			LastUsedAt  *time.Time
		}
		batch := []idle{}
		err := r.DB.Table("business_flows AS f").
			Select("f.id AS flow_id, f.project_id, f.name AS flow_name, f.owner_id AS assignee_id, published.created_at AS published_at, activity.last_used_at").
			Joins("JOIN business_releases published ON published.flow_id = f.id AND published.number = 1").
			Joins("LEFT JOIN business_flow_activities activity ON activity.flow_id = f.id").
			Joins("JOIN projects workspace ON workspace.id = f.project_id").
			Where("f.version > 0 AND f.id > ?", cursor).Where(activeBusinessWorkspace(r.DB)).
			Order("f.id").Limit(100).Find(&batch).Error
		if err != nil {
			return err
		}
		for _, candidate := range batch {
			item := candidate.BusinessMonitorAlert
			item.Kind, item.Severity, item.ObservedSince = domain.MonitorIdle, "low", candidate.PublishedAt
			if candidate.LastUsedAt != nil && candidate.LastUsedAt.After(item.ObservedSince) {
				item.ObservedSince = *candidate.LastUsedAt
			}
			// Existing published versions may have accepted runs that predate
			// the activity index. Query the last one by release.
			if monitorPastDue(item, rules, now) {
				var last domain.BusinessRun
				err := r.DB.Table("business_runs").Select("business_runs.created_at").
					Joins("JOIN business_releases v ON v.id = business_runs.release_id").
					Where("v.flow_id = ? AND v.number > 0", item.FlowID).Order("business_runs.created_at DESC").Take(&last).Error
				if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				if last.CreatedAt.After(item.ObservedSince) {
					item.ObservedSince = last.CreatedAt
				}
				if err := r.observeMonitorAlert(item, rules, now); err != nil {
					return err
				}
			}
		}
		if len(batch) < 100 {
			return nil
		}
		cursor = batch[len(batch)-1].FlowID
	}
}

func monitorPastDue(item domain.BusinessMonitorAlert, rules map[monitorRuleKey]domain.BusinessMonitorRule, now time.Time) bool {
	rule := monitorThreshold(rules, item)
	return rule.Enabled && !item.ObservedSince.IsZero() && now.Sub(item.ObservedSince) >= time.Duration(rule.Minutes)*time.Minute
}

func (r *BusinessMonitorRepo) observeMonitorAlert(item domain.BusinessMonitorAlert, rules map[monitorRuleKey]domain.BusinessMonitorRule, now time.Time) error {
	if !monitorPastDue(item, rules, now) {
		return nil
	}
	key := fmt.Sprintf("%s:%s:%s:%s:%s:%d:%d:%d", item.Kind, item.ProjectID, item.FlowID, item.RunID, item.NodeID, item.RunAttempt, item.NodeAttempt, item.ObservedSince.UnixMilli())
	hash := sha256.Sum256([]byte(key))
	item.ID, item.SeenAt = hex.EncodeToString(hash[:]), now
	var old domain.BusinessMonitorAlert
	err := r.DB.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&old, "id = ?", item.ID).Error
	if err == nil {
		if old.Status == "resolved" {
			// Re-observing the same incident after a rule or workspace change
			// must not leave an active problem marked as recovered.
			if err := r.DB.Model(&old).Updates(map[string]any{"status": "open", "opened_at": now, "seen_at": now, "recovered_at": nil, "snoozed_until": nil, "assignee_id": item.AssigneeID}).Error; err != nil {
				return err
			}
			if item.Kind == domain.MonitorApprovalOverdue {
				if err := enqueueMonitorDelivery(r.DB, item, "approval.overdue", now); err != nil {
					return err
				}
			}
			return enqueueMonitorDelivery(r.DB, item, "monitor.opened", now)
		}
		if old.SnoozedUntil != nil && !old.SnoozedUntil.After(now) && old.Status != "resolved" && old.Status != "closed" {
			if err := enqueueMonitorDelivery(r.DB, item, "monitor.opened", now); err != nil {
				return err
			}
			return r.DB.Model(&old).Updates(map[string]any{"seen_at": now, "snoozed_until": nil, "assignee_id": item.AssigneeID}).Error
		}
		return r.DB.Model(&old).Updates(map[string]any{"seen_at": now, "assignee_id": item.AssigneeID}).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	item.OpenedAt, item.Status = now, "open"
	if err := r.DB.Create(&item).Error; err != nil {
		return err
	}
	if item.Kind == domain.MonitorApprovalOverdue {
		if err := enqueueMonitorDelivery(r.DB, item, "approval.overdue", now); err != nil {
			return err
		}
	}
	return enqueueMonitorDelivery(r.DB, item, "monitor.opened", now)
}

func (r *BusinessMonitorRepo) recoverMonitorAlerts(now time.Time, idle bool) error {
	for {
		rows := []domain.BusinessMonitorAlert{}
		q := r.DB.Clauses(clause.Locking{Strength: "UPDATE"}).Where("status IN ? AND seen_at < ?", []string{"open", "acknowledged"}, now)
		// Frozen/archived workspaces were excluded from observation.
		q = q.Where("project_id IN (?)", r.DB.Table("projects AS workspace").Select("workspace.id").Where(activeBusinessWorkspace(r.DB)))
		if !idle {
			q = q.Where("kind <> ?", domain.MonitorIdle)
		}
		if err := q.Order("seen_at,id").Limit(100).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			if err := r.DB.Model(&row).Updates(map[string]any{"status": "resolved", "recovered_at": now}).Error; err != nil {
				return err
			}
			if err := enqueueMonitorDelivery(r.DB, row, "monitor.recovered", now); err != nil {
				return err
			}
		}
		if len(rows) < 100 {
			return nil
		}
	}
}

func (r *BusinessMonitorRepo) BusinessMonitorHistory(project, id string) ([]domain.BusinessAuditEvent, error) {
	items := []domain.BusinessAuditEvent{}
	err := r.DB.Where("project_id = ? AND target = ? AND action LIKE ?", project, id, "monitor.%").Order("id DESC").Limit(50).Find(&items).Error
	return items, err
}

func recordBusinessFlowActivity(tx *gorm.DB, id string, at time.Time) error {
	if id == "" || at.IsZero() {
		return nil
	}
	item := domain.BusinessFlowActivity{FlowID: id, LastUsedAt: at}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&item).Error; err != nil {
		return err
	}
	return tx.Model(&item).Where("last_used_at < ?", at).Update("last_used_at", at).Error
}
