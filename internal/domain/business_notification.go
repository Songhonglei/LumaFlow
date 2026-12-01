package domain

import "time"

// BusinessNotification is a durable business run outcome visible to the initiator.
type BusinessNotification struct {
	ID        uint64     `json:"id" gorm:"primaryKey;autoIncrement"`
	ProjectID string     `json:"-" gorm:"size:64;index:idx_business_notification_owner,priority:1;not null"`
	OwnerID   int64      `json:"-" gorm:"index:idx_business_notification_owner,priority:2;not null"`
	RunID     string     `json:"runId" gorm:"size:64;not null"`
	EventKey  string     `json:"-" gorm:"size:96;uniqueIndex;not null"`
	Name      string     `json:"name" gorm:"size:160;not null"`
	Status    string     `json:"status" gorm:"size:16;not null"`
	Attempt   int        `json:"attempt"`
	CreatedAt time.Time  `json:"createdAt"`
	ReadAt    *time.Time `json:"readAt,omitempty"`
}
