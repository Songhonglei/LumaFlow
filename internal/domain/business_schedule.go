package domain

import "time"

// BusinessSchedule starts a fixed published workflow with saved, validated inputs.
type BusinessSchedule struct {
	ID        string         `json:"id" gorm:"size:64;primaryKey"`
	ProjectID string         `json:"projectId" gorm:"size:64;index;not null"`
	ReleaseID string         `json:"releaseId" gorm:"size:80;not null"`
	FlowName  string         `json:"flowName" gorm:"size:160;not null"`
	Version   int            `json:"version"`
	OwnerID   int64          `json:"ownerId"`
	Name      string         `json:"name" gorm:"size:160;not null"`
	Cron      string         `json:"cron" gorm:"size:100;not null"`
	TimeZone  string         `json:"timeZone" gorm:"size:100;not null"`
	Input     map[string]any `json:"-" gorm:"serializer:json;type:mediumtext"`
	NextAt    time.Time      `json:"nextAt" gorm:"index:idx_business_schedule_due,priority:2"`
	LastAt    *time.Time     `json:"lastAt,omitempty"`
	LastRunID string         `json:"lastRunId,omitempty" gorm:"size:64"`
	LastError string         `json:"lastError,omitempty" gorm:"type:text"`
	Disabled  bool           `json:"disabled" gorm:"index:idx_business_schedule_due,priority:1"`
	CreatedAt time.Time      `json:"createdAt"`
}
