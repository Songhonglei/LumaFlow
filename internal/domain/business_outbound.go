package domain

import "time"

type BusinessSubscription struct {
	ID           string    `json:"id" gorm:"size:36;primaryKey"`
	ProjectID    string    `json:"-" gorm:"size:64;index;not null"`
	Name         string    `json:"name" gorm:"size:160;not null"`
	ChannelID    string    `json:"channelId,omitempty" gorm:"size:36;index"`
	RouteVersion int       `json:"-" gorm:"not null;default:0"`
	Endpoint     string    `json:"endpoint,omitempty" gorm:"type:text;not null"`
	KeyID        string    `json:"keyId,omitempty" gorm:"size:100;not null"`
	FlowID       string    `json:"flowId,omitempty" gorm:"size:64;not null"`
	Events       []string  `json:"events" gorm:"serializer:json;type:text;not null"`
	Disabled     bool      `json:"disabled"`
	CreatedAt    time.Time `json:"createdAt"`
}

type BusinessDelivery struct {
	ID             string    `json:"id" gorm:"size:64;primaryKey;index:idx_business_delivery_project_date,priority:3"`
	SubscriptionID string    `json:"-" gorm:"size:36;index;not null"`
	ProjectID      string    `json:"-" gorm:"size:64;not null;index:idx_business_delivery_project_date,priority:1;index:idx_business_delivery_project_channel,priority:1"`
	ChannelID      *string   `json:"-" gorm:"size:36;index:idx_business_delivery_project_channel,priority:2"`
	RouteVersion   int       `json:"-" gorm:"not null;default:0"`
	FlowID         string    `json:"flowId,omitempty" gorm:"size:64"`
	AlertID        string    `json:"alertId,omitempty" gorm:"size:64;index"`
	RunID          string    `json:"runId,omitempty" gorm:"size:64"`
	NodeID         string    `json:"nodeId,omitempty" gorm:"size:40"`
	Event          string    `json:"event" gorm:"size:32;not null"`
	Attempt        int       `json:"runAttempt,omitempty"`
	Status         string    `json:"status" gorm:"size:16;not null;index:idx_business_delivery_due,priority:1"`
	LeaseVersion   int64     `json:"-" gorm:"not null;default:0"`
	RecipientID    int64     `json:"-"`
	Tries          int       `json:"tries"`
	LastCode       int       `json:"lastCode,omitempty"`
	LastError      string    `json:"lastError,omitempty" gorm:"size:160"`
	DueAt          time.Time `json:"dueAt" gorm:"index:idx_business_delivery_due,priority:2"`
	CreatedAt      time.Time `json:"createdAt" gorm:"index:idx_business_delivery_project_date,priority:2"`
}

// BusinessNotificationChannel is a platform-managed destination. Only the
// worker reads the encrypted provider configuration.
type BusinessNotificationChannel struct {
	ID         string    `json:"id" gorm:"size:36;primaryKey"`
	Name       string    `json:"name" gorm:"size:160;not null"`
	Kind       string    `json:"kind" gorm:"size:24;not null"`
	Spaces     []string  `json:"spaces" gorm:"serializer:json;type:text;not null"`
	Credential string    `json:"-" gorm:"type:text;not null"`
	Disabled   bool      `json:"disabled"`
	CreatedAt  time.Time `json:"createdAt"`
}

type BusinessNotificationRecipient struct {
	ChannelID  string `json:"channelId" gorm:"size:36;primaryKey;uniqueIndex:idx_business_recipient_external,priority:1"`
	UserID     int64  `json:"userId" gorm:"primaryKey;autoIncrement:false"`
	ExternalID string `json:"externalId" gorm:"size:256;not null;uniqueIndex:idx_business_recipient_external,priority:2"`
}
