package domain

import (
	"strconv"
	"time"
)

// BusinessFlow is the editable definition owned by a workspace.
type BusinessFlow struct {
	ID        string          `json:"id" gorm:"size:64;primaryKey"`
	ProjectID string          `json:"projectId" gorm:"size:64;index;not null"`
	Name      string          `json:"name" gorm:"size:160;not null"`
	Revision  int             `json:"revision"`
	Version   int             `json:"version"`
	Fields    []BusinessField `json:"fields" gorm:"serializer:json;type:mediumtext"`
	Nodes     []BusinessNode  `json:"nodes" gorm:"serializer:json;type:mediumtext"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type BusinessField struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}

type BusinessNode struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Type     string            `json:"type"`
	Config   string            `json:"config,omitempty"`
	Prompt   string            `json:"prompt,omitempty"`
	Assignee int64             `json:"assignee,omitempty"`
	Mapping  map[string]string `json:"mapping,omitempty"`
	After    []string          `json:"after,omitempty"`
	Route    string            `json:"route,omitempty"`
	Field    string            `json:"field,omitempty"`
	Equals   string            `json:"equals,omitempty"`
}

// BusinessRelease freezes form, workflow and execution definitions.
type BusinessRelease struct {
	ID         string             `json:"id" gorm:"size:80;primaryKey"`
	FlowID     string             `json:"flowId" gorm:"size:64;index;not null"`
	ProjectID  string             `json:"projectId" gorm:"size:64;index;not null"`
	Number     int                `json:"number"`
	Definition BusinessFlow       `json:"definition" gorm:"serializer:json;type:mediumtext"`
	Workflow   WorkflowDefinition `json:"-" gorm:"serializer:json;type:mediumtext"`
	CreatedAt  time.Time          `json:"createdAt"`
}

type BusinessApp struct {
	ID          string    `json:"id" gorm:"size:64;primaryKey"`
	ProjectID   string    `json:"projectId" gorm:"size:64;index;not null"`
	Name        string    `json:"name" gorm:"size:160;not null"`
	Flows       []string  `json:"flows" gorm:"serializer:json;type:mediumtext"`
	Columns     []string  `json:"columns" gorm:"serializer:json;type:mediumtext"`
	Description string    `json:"description" gorm:"size:250"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type BusinessRun struct {
	ID          string         `json:"id" gorm:"size:64;primaryKey"`
	ProjectID   string         `json:"projectId" gorm:"size:64;index;not null"`
	AppID       string         `json:"appId" gorm:"size:64;index;not null"`
	ReleaseID   string         `json:"releaseId" gorm:"size:80;not null"`
	OwnerID     int64          `json:"ownerId" gorm:"index;not null"`
	RequestKey  string         `json:"-" gorm:"size:64;uniqueIndex;not null"`
	RequestHash string         `json:"-" gorm:"size:64;not null"`
	Attempt     int            `json:"attempt"`
	Input       map[string]any `json:"input" gorm:"serializer:json;type:mediumtext"`
	PriorRuns   []string       `json:"priorRuns" gorm:"serializer:json;type:mediumtext"`
	LaunchError string         `json:"launchError,omitempty" gorm:"type:text"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
}

func (r BusinessRun) EngineID() string {
	return BusinessEngineID(r.ID, r.Attempt)
}

func BusinessEngineID(runID string, attempt int) string {
	return "luma-" + runID + "-" + strconv.Itoa(attempt)
}

type BusinessDecision struct {
	ID        string    `json:"id" gorm:"size:128;primaryKey"`
	RunID     string    `json:"runId" gorm:"size:64;index;not null"`
	Attempt   int       `json:"attempt"`
	NodeID    string    `json:"nodeId" gorm:"size:40"`
	ActorID   int64     `json:"actorId"`
	Action    string    `json:"action" gorm:"size:16"`
	Note      string    `json:"note" gorm:"type:text"`
	Applied   bool      `json:"applied"`
	CreatedAt time.Time `json:"createdAt"`
}
