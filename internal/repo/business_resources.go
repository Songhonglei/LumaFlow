package repo

import (
	"errors"
	"fmt"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	BusinessResourceVoided  = "voided"
	BusinessResourceDeleted = "deleted"
)

var ErrBusinessResource = errors.New("流程资源不可用")

type BusinessResourceKey struct {
	Type string
	ID   string
}

// WithBusinessResources serializes resource changes with new workflow references
// and run reservations in the same workspace.
func (r *BusinessWorkflowRepo) WithBusinessResources(projectID string, work func(*BusinessWorkflowRepo) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var project projectRow
		if err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Take(&project, "id = ?", projectID).Error; err != nil {
			return err
		}
		return work(&BusinessWorkflowRepo{db: tx})
	})
}

func businessResource(node domain.BusinessNode) BusinessResourceKey {
	switch node.Type {
	case "agent": // Legacy published role nodes still enforce their resource grants.
		return BusinessResourceKey{"agent", node.Config}
	case "api", "external_agent", "llm", "mcp":
		return BusinessResourceKey{"connection", node.Config}
	}
	return BusinessResourceKey{}
}

func (r *BusinessWorkflowRepo) BusinessResourceStates(projectID string) (map[BusinessResourceKey]string, error) {
	rows, err := r.BusinessResourceSettings(projectID)
	if err != nil {
		return nil, err
	}
	states := make(map[BusinessResourceKey]string, len(rows))
	for _, row := range rows {
		states[BusinessResourceKey{row.ResourceType, row.ResourceID}] = row.State
	}
	return states, nil
}

func (r *BusinessWorkflowRepo) BusinessResourceReferences(projectID string) (map[BusinessResourceKey]bool, error) {
	var flows []domain.BusinessFlow
	if err := r.db.Select("nodes").Where("project_id = ?", projectID).Find(&flows).Error; err != nil {
		return nil, err
	}
	var releases []domain.BusinessRelease
	if err := r.db.Select("definition", "workflow").Where("project_id = ?", projectID).Find(&releases).Error; err != nil {
		return nil, err
	}
	references := make(map[BusinessResourceKey]bool)
	add := func(flow domain.BusinessFlow) {
		for _, node := range flow.Nodes {
			key := businessResource(node)
			if key.ID != "" {
				references[key] = true
			}
		}
	}
	for _, flow := range flows {
		add(flow)
	}
	for _, release := range releases {
		add(release.ExecutionDefinition())
	}
	return references, nil
}

func (r *BusinessWorkflowRepo) SetBusinessResourceState(projectID string, key BusinessResourceKey, state string) error {
	row := domain.BusinessResourceState{ProjectID: projectID, ResourceType: key.Type, ResourceID: key.ID, State: state}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "resource_type"}, {Name: "resource_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"state", "updated_at"}),
	}).Create(&row).Error
}

func (r *BusinessWorkflowRepo) CheckBusinessResources(flow domain.BusinessFlow, allowVoided bool) error {
	states, err := r.BusinessResourceStates(flow.ProjectID)
	if err != nil {
		return err
	}
	shared := map[string]domain.BusinessSharedResource{}
	if !allowVoided {
		rows, err := r.BusinessSharedResourcesForFlow(flow)
		if err != nil {
			return err
		}
		for _, row := range rows {
			shared[row.ID] = row
		}
	}
	for _, node := range flow.Nodes {
		key := businessResource(node)
		state := states[key]
		if !allowVoided && IsBusinessSharedID(key.ID) {
			resource := shared[key.ID]
			if state != BusinessResourceEnabled || resource.Disabled || !resource.Allows(flow.ProjectID) || resource.Kind != node.Type {
				return fmt.Errorf("%w，节点「%s」的共享资源未启用或未获授权", ErrBusinessResource, node.Name)
			}
		}
		switch {
		case state == BusinessResourceDeleted:
			return fmt.Errorf("%w，节点「%s」使用了已删除的资源，请重新选择", ErrBusinessResource, node.Name)
		case state == BusinessResourceVoided && !allowVoided:
			return fmt.Errorf("%w，节点「%s」使用了已作废的资源，请替换后发布流程", ErrBusinessResource, node.Name)
		}
	}
	return nil
}
