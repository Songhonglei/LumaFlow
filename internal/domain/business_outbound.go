package domain

import "time"

type BusinessSubscription struct {
	ID        string    `json:"id" gorm:"size:36;primaryKey"`
	ProjectID string    `json:"-" gorm:"size:64;index;not null"`
	Name      string    `json:"name" gorm:"size:160;not null"`
	Endpoint  string    `json:"endpoint" gorm:"type:text;not null"`
	KeyID     string    `json:"keyId" gorm:"size:100;not null"`
	FlowID    string    `json:"flowId,omitempty" gorm:"size:64;not null"`
	Events    []string  `json:"events" gorm:"serializer:json;type:text;not null"`
	Disabled  bool      `json:"disabled"`
	CreatedAt time.Time `json:"createdAt"`
}

type BusinessDelivery struct {
	ID             string    `json:"id" gorm:"size:64;primaryKey"`
	SubscriptionID string    `json:"-" gorm:"size:36;index;not null"`
	ProjectID      string    `json:"-" gorm:"size:64;not null"`
	FlowID         string    `json:"flowId,omitempty" gorm:"size:64"`
	RunID          string    `json:"runId,omitempty" gorm:"size:64"`
	NodeID         string    `json:"nodeId,omitempty" gorm:"size:40"`
	Event          string    `json:"event" gorm:"size:32;not null"`
	Attempt        int       `json:"runAttempt,omitempty"`
	Status         string    `json:"status" gorm:"size:16;not null;index:idx_business_delivery_due,priority:1"`
	Tries          int       `json:"tries"`
	LastCode       int       `json:"lastCode,omitempty"`
	LastError      string    `json:"lastError,omitempty" gorm:"size:160"`
	DueAt          time.Time `json:"dueAt" gorm:"index:idx_business_delivery_due,priority:2"`
	CreatedAt      time.Time `json:"createdAt"`
}
