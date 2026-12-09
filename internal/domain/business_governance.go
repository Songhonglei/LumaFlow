package domain

import "time"

type BusinessUserProfile struct {
	UserID      int64      `json:"-" gorm:"primaryKey;autoIncrement:false"`
	DisplayName string     `json:"displayName" gorm:"size:128"`
	Email       string     `json:"email" gorm:"size:254"`
	WorkEmail   string     `json:"-" gorm:"size:254"`
	WorkMobile  string     `json:"-" gorm:"size:24"`
	Avatar      string     `json:"avatar" gorm:"type:mediumtext"`
	Disabled    bool       `json:"disabled" gorm:"not null;default:false"`
	SessionFrom *time.Time `json:"-"`
}

type BusinessAuditEvent struct {
	ID         int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	ProjectID  string    `json:"projectId,omitempty" gorm:"size:64;index"`
	ActorID    int64     `json:"actorId"`
	Target     string    `json:"target" gorm:"size:160"`
	Action     string    `json:"action" gorm:"size:64"`
	Detail     string    `json:"detail,omitempty" gorm:"size:512"`
	CreatedAt  time.Time `json:"createdAt"`
	TargetName string    `json:"targetName,omitempty" gorm:"->;-:migration"`
}
