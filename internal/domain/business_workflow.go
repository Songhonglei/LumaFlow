package domain

import (
	"slices"
	"strconv"
	"time"
)

// BusinessFlow is the editable definition owned by a workspace.
type BusinessFlow struct {
	ID        string          `json:"id" gorm:"size:64;primaryKey"`
	ProjectID string          `json:"projectId" gorm:"size:64;index;not null"`
	CreatedBy int64           `json:"createdBy,omitempty" gorm:"not null;default:0"`
	AdminIDs  []int64         `json:"adminIds,omitempty" gorm:"serializer:json;type:mediumtext"`
	OwnerID   int64           `json:"ownerId,omitempty" gorm:"not null;default:0"`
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
	Width    string   `json:"width,omitempty"` // Empty means full width for earlier definitions.
}

type BusinessNode struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Type           string            `json:"type"`
	Config         string            `json:"config,omitempty"`
	Prompt         string            `json:"prompt,omitempty"`
	ApprovalMode   string            `json:"approvalMode,omitempty"`
	ApprovalSource string            `json:"approvalSource,omitempty"`
	Assignees      []int64           `json:"assignees,omitempty"`
	Assignee       int64             `json:"assignee,omitempty"`
	Constants      map[string]any    `json:"constants,omitempty"`
	Outputs        map[string]string `json:"outputs,omitempty"`
	Mapping        map[string]string `json:"mapping,omitempty"`
	After          []string          `json:"after,omitempty"`
	Route          string            `json:"route,omitempty"`
	Field          string            `json:"field,omitempty"`
	Equals         string            `json:"equals,omitempty"`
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

func (r BusinessRelease) ExecutionDefinition() BusinessFlow {
	definition := r.Definition
	if len(r.Workflow.BusinessExecutionNodes) != 0 {
		definition.Nodes = r.Workflow.BusinessExecutionNodes
	}
	return definition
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
	ID                string             `json:"id" gorm:"size:64;primaryKey"`
	ProjectID         string             `json:"projectId" gorm:"size:64;index;not null"`
	AppID             string             `json:"appId" gorm:"size:64;index;not null"`
	ScheduleID        string             `json:"scheduleId,omitempty" gorm:"size:64"`
	WebhookID         string             `json:"webhookId,omitempty" gorm:"size:64"`
	ReleaseID         string             `json:"releaseId" gorm:"size:80;not null"`
	OwnerID           int64              `json:"ownerId" gorm:"index;not null"`
	RequestKey        string             `json:"-" gorm:"size:64;uniqueIndex;not null"`
	RequestHash       string             `json:"-" gorm:"size:64;not null"`
	Attempt           int                `json:"attempt"`
	Input             map[string]any     `json:"input" gorm:"serializer:json;type:mediumtext"`
	Documents         []BusinessDocument `json:"-" gorm:"-"`
	Proxies           map[int64]int64    `json:"-" gorm:"-"`
	ApprovalAssignees map[string]int64   `json:"-" gorm:"serializer:json;type:mediumtext"`
	PriorRuns         []string           `json:"priorRuns" gorm:"serializer:json;type:mediumtext"`
	LaunchUntil       int64              `json:"-" gorm:"not null;default:0"`
	LaunchError       string             `json:"launchError,omitempty" gorm:"type:text"`
	CreatedAt         time.Time          `json:"createdAt"`
	UpdatedAt         time.Time          `json:"updatedAt"`
}

// BusinessWebhook starts one published workflow version on behalf of its creator.
type BusinessWebhook struct {
	ID          string    `json:"id" gorm:"size:64;primaryKey"`
	ProjectID   string    `json:"projectId" gorm:"size:64;index;not null"`
	Name        string    `json:"name" gorm:"size:160;not null"`
	ReleaseID   string    `json:"releaseId" gorm:"size:80;not null"`
	FlowName    string    `json:"flowName" gorm:"size:160;not null"`
	Version     int       `json:"version"`
	OwnerID     int64     `json:"ownerId" gorm:"not null"`
	SecretHash  string    `json:"-" gorm:"size:64;not null"`
	KeyHint     string    `json:"keyHint,omitempty" gorm:"size:24"`
	KeyRevision int       `json:"keyRevision" gorm:"not null;default:0"`
	Disabled    bool      `json:"disabled"`
	CreatedAt   time.Time `json:"createdAt"`
}

func (r BusinessRun) EngineID() string {
	return BusinessEngineID(r.ID, r.Attempt)
}

func BusinessEngineID(runID string, attempt int) string {
	return "luma-" + runID + "-" + strconv.Itoa(attempt)
}

type BusinessDecision struct {
	ID          string    `json:"id" gorm:"size:128;primaryKey"`
	RunID       string    `json:"runId" gorm:"size:64;index;not null"`
	Attempt     int       `json:"attempt"`
	NodeID      string    `json:"nodeId" gorm:"size:40"`
	Partial     bool      `json:"partial,omitempty" gorm:"not null;default:false"`
	PrincipalID int64     `json:"principalId,omitempty" gorm:"not null;default:0"`
	ActorID     int64     `json:"actorId"`
	Action      string    `json:"action" gorm:"size:16"`
	Note        string    `json:"note" gorm:"type:text"`
	Applied     bool      `json:"applied"`
	CreatedAt   time.Time `json:"createdAt"`
}

// BusinessConnection defines one operation used by a workflow node. Secret
// names reference deployment configuration; credential values are never stored.
type BusinessConnection struct {
	ID             string   `json:"id" gorm:"size:64;primaryKey"`
	ProjectID      string   `json:"-" gorm:"size:64;index;not null"`
	BusinessFlowID string   `json:"-" gorm:"size:64;not null;default:''"`
	Name           string   `json:"name" gorm:"size:160;not null"`
	Kind           string   `json:"kind" gorm:"size:32;not null"`
	Endpoint       string   `json:"endpoint" gorm:"type:text;not null"`
	StatusEndpoint string   `json:"statusEndpoint,omitempty" gorm:"type:text"`
	Method         string   `json:"method,omitempty" gorm:"size:8"`
	Secret         string   `json:"secretEnv,omitempty" gorm:"size:100"`
	Operation      string   `json:"operation,omitempty" gorm:"size:160"`
	Model          string   `json:"model,omitempty" gorm:"size:160"`
	Projects       []string `json:"projects,omitempty" gorm:"-"`
}

// BusinessResourceState records a workspace's lifecycle decision without modifying shared assets.
type BusinessResourceState struct {
	ProjectID    string         `gorm:"size:64;primaryKey"`
	ResourceType string         `gorm:"size:16;primaryKey"`
	ResourceID   string         `gorm:"size:128;primaryKey"`
	State        string         `gorm:"size:16;not null"`
	Overrides    map[string]any `gorm:"serializer:json;type:mediumtext"`
	UpdatedAt    time.Time
}

// BusinessSharedResource stores platform-owned configuration and its current access scope.
// The published workflow carries an execution snapshot of the selected configuration.
type BusinessSharedResource struct {
	ID         string             `json:"id" gorm:"size:64;primaryKey"`
	Name       string             `json:"name" gorm:"size:160;not null"`
	Kind       string             `json:"kind" gorm:"size:32;not null"`
	Revision   int                `json:"revision"`
	Scope      string             `json:"scope" gorm:"size:16;not null"`
	Projects   []string           `json:"projects" gorm:"serializer:json;type:mediumtext"`
	Disabled   bool               `json:"disabled"`
	Connection BusinessConnection `json:"connection" gorm:"serializer:json;type:mediumtext"`
	Defaults   map[string]any     `json:"defaults" gorm:"serializer:json;type:mediumtext"`
	UpdatedAt  time.Time          `json:"updatedAt"`
}

func (r BusinessSharedResource) Allows(projectID string) bool {
	return r.Scope == "all" || slices.Contains(r.Projects, projectID)
}
