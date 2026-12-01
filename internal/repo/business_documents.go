package repo

import (
	"agentflow/internal/domain"

	"gorm.io/gorm"
)

func saveBusinessDocuments(tx *gorm.DB, run domain.BusinessRun) error {
	for _, doc := range run.Documents {
		doc.RunID, doc.Attempt = run.ID, run.Attempt
		if err := tx.Create(&doc).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *BusinessWorkflowRepo) BusinessDocuments(runID string) ([]domain.BusinessDocument, error) {
	items := []domain.BusinessDocument{}
	err := r.db.Omit("data").Where("run_id = ?", runID).Order("attempt DESC, field_key ASC").Find(&items).Error
	return items, err
}

func (r *BusinessWorkflowRepo) BusinessDocument(runID string, attempt int, field string) (domain.BusinessDocument, error) {
	var doc domain.BusinessDocument
	err := r.db.Take(&doc, "run_id = ? AND attempt = ? AND field_key = ?", runID, attempt, field).Error
	return doc, err
}
