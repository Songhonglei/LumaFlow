package domain

import "time"

const (
	MonitorStalled         = "stalled"
	MonitorApprovalOverdue = "approval_overdue"
	MonitorApprovalApply   = "approval_apply"
	MonitorIdle            = "idle"
)

type BusinessMonitorRule struct {
	SpaceID   string     `json:"spaceId" gorm:"size:64;primaryKey"`
	FlowID    string     `json:"flowId" gorm:"size:64;primaryKey"`
	Kind      string     `json:"kind" gorm:"size:24;primaryKey"`
	Minutes   int        `json:"minutes"`
	Enabled   bool       `json:"enabled"`
	DeletedAt *time.Time `json:"-"`
	ScopeKey  *string    `json:"-" gorm:"size:96;uniqueIndex"`
}

func DefaultBusinessMonitorRules() []BusinessMonitorRule {
	return []BusinessMonitorRule{
		{Kind: MonitorStalled, Minutes: 120, Enabled: true},
		{Kind: MonitorApprovalOverdue, Minutes: 1440, Enabled: true},
		{Kind: MonitorApprovalApply, Minutes: 15, Enabled: true},
		{Kind: MonitorIdle, Minutes: 129600, Enabled: true},
	}
}

type BusinessMonitorAlert struct {
	ID            string     `json:"id" gorm:"size:64;primaryKey"`
	ProjectID     string     `json:"projectId" gorm:"size:64;index:idx_monitor_alert_scope,priority:1"`
	FlowID        string     `json:"flowId" gorm:"size:64;index"`
	FlowName      string     `json:"flowName" gorm:"size:160"`
	RunID         string     `json:"runId,omitempty" gorm:"size:64"`
	NodeID        string     `json:"nodeId,omitempty" gorm:"size:64"`
	NodeName      string     `json:"nodeName,omitempty" gorm:"type:text"`
	RunAttempt    int        `json:"runAttempt,omitempty"`
	NodeAttempt   int        `json:"nodeAttempt,omitempty"`
	AssigneeID    int64      `json:"assigneeId,omitempty"`
	Kind          string     `json:"kind" gorm:"size:24;index:idx_monitor_alert_scope,priority:2"`
	Severity      string     `json:"severity" gorm:"size:12"`
	Status        string     `json:"status" gorm:"size:16;index:idx_monitor_alert_scope,priority:3"`
	ObservedSince time.Time  `json:"observedSince"`
	OpenedAt      time.Time  `json:"openedAt"`
	SeenAt        time.Time  `json:"-" gorm:"index"`
	RecoveredAt   *time.Time `json:"recoveredAt,omitempty"`
	SnoozedUntil  *time.Time `json:"snoozedUntil,omitempty"`
	HandledBy     int64      `json:"handledBy,omitempty"`
	Note          string     `json:"note,omitempty" gorm:"size:500"`
}

type BusinessMonitorScan struct {
	ID       string     `json:"-" gorm:"size:16;primaryKey"`
	LastAt   *time.Time `json:"lastAt,omitempty"`
	IdleAt   *time.Time `json:"idleAt,omitempty"`
	FailedAt *time.Time `json:"failedAt,omitempty"`
}

type BusinessFlowActivity struct {
	FlowID     string `gorm:"size:64;primaryKey"`
	LastUsedAt time.Time
}
