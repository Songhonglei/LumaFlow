package repo

import (
	"encoding/hex"
	"strings"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const BusinessSharedPrefix = "shared_"
const BusinessResourceEnabled = "enabled"

func IsBusinessSharedID(id string) bool {
	suffix, ok := strings.CutPrefix(id, BusinessSharedPrefix)
	if !ok || len(suffix) != 32 {
		return false
	}
	_, err := hex.DecodeString(suffix)
	return err == nil && suffix == strings.ToLower(suffix)
}

func (r *BusinessWorkflowRepo) BusinessSharedResources() ([]domain.BusinessSharedResource, error) {
	var rows []domain.BusinessSharedResource
	err := r.db.Order("name, id").Find(&rows).Error
	return rows, err
}

func (r *BusinessWorkflowRepo) SaveBusinessSharedResource(resource domain.BusinessSharedResource) (domain.BusinessSharedResource, error) {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if resource.Revision == 0 && !resource.Disabled {
			resource.Revision = 1
			return tx.Create(&resource).Error
		}
		var previous domain.BusinessSharedResource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&previous, "id = ?", resource.ID).Error; err != nil {
			return err
		}
		if previous.Revision != resource.Revision || previous.Kind != resource.Kind {
			return ErrBusinessRevision
		}
		resource.Revision++
		return tx.Save(&resource).Error
	})
	return resource, err
}

func (r *BusinessWorkflowRepo) BusinessResourceSettings(projectID string) ([]domain.BusinessResourceState, error) {
	var rows []domain.BusinessResourceState
	err := r.db.Where("project_id = ?", projectID).Find(&rows).Error
	return rows, err
}

func (r *BusinessWorkflowRepo) SaveBusinessResourceOverrides(projectID string, key BusinessResourceKey, overrides map[string]any) error {
	row := domain.BusinessResourceState{ProjectID: projectID, ResourceType: key.Type, ResourceID: key.ID,
		State: BusinessResourceEnabled, Overrides: overrides}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "resource_type"}, {Name: "resource_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"overrides", "state", "updated_at"}),
	}).Create(&row).Error
}

func sharedResourceIDs(flow domain.BusinessFlow) []string {
	var ids []string
	for _, node := range flow.Nodes {
		key := businessResource(node)
		if IsBusinessSharedID(key.ID) {
			ids = append(ids, key.ID)
		}
	}
	return ids
}

func (r *BusinessWorkflowRepo) BusinessSharedResourcesForFlow(flow domain.BusinessFlow) ([]domain.BusinessSharedResource, error) {
	ids := sharedResourceIDs(flow)
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []domain.BusinessSharedResource
	err := r.db.Clauses(clause.Locking{Strength: "SHARE"}).Where("id IN ?", ids).Order("id").Find(&rows).Error
	return rows, err
}

func (r *BusinessWorkflowRepo) LockBusinessSharedResource(id string) (domain.BusinessSharedResource, error) {
	var row domain.BusinessSharedResource
	err := r.db.Clauses(clause.Locking{Strength: "SHARE"}).First(&row, "id = ?", id).Error
	return row, err
}

func (r *BusinessWorkflowRepo) SetBusinessSharedResourceStatus(id string, revision int, disabled bool) error {
	result := r.db.Model(&domain.BusinessSharedResource{}).Where("id = ? AND revision = ?", id, revision).
		Updates(map[string]any{"disabled": disabled, "revision": gorm.Expr("revision + 1")})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrBusinessRevision
	}
	return nil
}
