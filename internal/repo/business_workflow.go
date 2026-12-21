package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BusinessWorkflowRepo struct{ db *gorm.DB }

var ErrBusinessRevision = errors.New("配置已更新，请刷新后重试")
var ErrBusinessRequestConflict = errors.New("此提交编号已用于不同的流程输入")

type BusinessFlowOverview struct {
	domain.BusinessFlow `gorm:"embedded"`
	OwnerName           string `json:"ownerName,omitempty"`
	PublishedRevision   int    `json:"publishedRevision"`
}

func (r *BusinessWorkflowRepo) BusinessFlows(projectID string) ([]BusinessFlowOverview, error) {
	var flows []BusinessFlowOverview
	err := r.db.Table("business_flows AS f").
		Select("f.*, COALESCE(NULLIF(profile.display_name, ''), u.login_name, '') AS owner_name, COALESCE(JSON_EXTRACT(v.definition, '$.revision'), 0) AS published_revision").
		Joins("LEFT JOIN users AS u ON u.id = f.owner_id").
		Joins("LEFT JOIN business_user_profiles AS profile ON profile.user_id = f.owner_id").
		Joins("LEFT JOIN business_releases AS v ON v.flow_id = f.id AND v.number = f.version AND f.version > 0").
		Where("f.project_id = ?", projectID).Order("f.updated_at DESC").Find(&flows).Error
	return flows, err
}

func (r *BusinessWorkflowRepo) BusinessApproverEnabled(id int64) bool {
	users := UsersRepo{deps: &deps{DB: r.db}}
	return users.BusinessAccountEnabled(id)
}

func (r *BusinessWorkflowRepo) BusinessFlow(id string) (domain.BusinessFlow, error) {
	var flow domain.BusinessFlow
	err := r.db.First(&flow, "id = ?", id).Error
	return flow, err
}

func (r *BusinessWorkflowRepo) SaveBusinessFlow(flow domain.BusinessFlow, allowed func(domain.Project, domain.BusinessFlow) bool) (domain.BusinessFlow, error) {
	err := r.WithBusinessResources(flow.ProjectID, func(resources *BusinessWorkflowRepo) error {
		if err := resources.CheckBusinessResources(flow, true); err != nil {
			return err
		}
		tx := resources.db
		var previous domain.BusinessFlow
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&previous, "id = ?", flow.ID).Error
		if err == nil || (errors.Is(err, gorm.ErrRecordNotFound) && flow.Revision == 0) {
			scope := previous
			if scope.ID == "" {
				scope = flow
			}
			if check := resources.checkBusinessFlowAccess(flow.ProjectID, scope, allowed); check != nil {
				return check
			}
		}
		if errors.Is(err, gorm.ErrRecordNotFound) && flow.Revision == 0 {
			flow.Revision = 1
			flow.Version = 0
			return tx.Create(&flow).Error
		}
		if err != nil {
			return err
		}
		if previous.Revision != flow.Revision || previous.ProjectID != flow.ProjectID {
			return ErrBusinessRevision
		}
		flow.CreatedBy, flow.OwnerID, flow.AdminIDs = previous.CreatedBy, previous.OwnerID, previous.AdminIDs
		if flow.Name == previous.Name && reflect.DeepEqual(flow.Fields, previous.Fields) && reflect.DeepEqual(flow.Nodes, previous.Nodes) {
			flow = previous
			return nil
		}
		flow.Version = previous.Version
		flow.Revision++
		return tx.Save(&flow).Error
	})
	return flow, err
}

func (r *BusinessWorkflowRepo) PublishBusinessFlow(projectID, id string, revision int, allowed func(domain.Project, domain.BusinessFlow) bool, compile func(*BusinessWorkflowRepo, domain.BusinessFlow) (domain.WorkflowDefinition, error)) (domain.BusinessRelease, error) {
	var release domain.BusinessRelease
	err := r.WithBusinessResources(projectID, func(resources *BusinessWorkflowRepo) error {
		tx := resources.db
		var flow domain.BusinessFlow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&flow, "id = ?", id).Error; err != nil {
			return err
		}
		if flow.Revision != revision || flow.ProjectID != projectID {
			return ErrBusinessRevision
		}
		if err := resources.checkBusinessFlowAccess(projectID, flow, allowed); err != nil {
			return err
		}
		if err := resources.CheckBusinessResources(flow, false); err != nil {
			return err
		}
		var previous domain.BusinessRelease
		if flow.Version > 0 {
			if err := tx.First(&previous, "id = ?", fmt.Sprintf("%s-v%d", flow.ID, flow.Version)).Error; err != nil {
				return err
			}
			if previous.Definition.Revision == revision && len(sharedResourceIDs(flow)) == 0 {
				release = previous
				return nil
			}
		}
		flow.Version++
		wf, err := compile(resources, flow)
		if err != nil {
			return err
		}
		if previous.ID != "" && previous.Definition.Revision == revision &&
			reflect.DeepEqual(previous.Workflow.BusinessResourcePins, wf.BusinessResourcePins) {
			release = previous
			return nil
		}
		release = domain.BusinessRelease{ID: wf.ID, FlowID: id, ProjectID: flow.ProjectID, Number: flow.Version, Definition: flow, Workflow: wf}
		if err := tx.Create(&release).Error; err != nil {
			return err
		}
		return tx.Model(&flow).Update("version", flow.Version).Error
	})
	return release, err
}

func (r *BusinessWorkflowRepo) checkBusinessFlowAccess(project string, flow domain.BusinessFlow, allowed func(domain.Project, domain.BusinessFlow) bool) error {
	projects := ProjectsRepo{deps: &deps{DB: r.db}}
	space, err := projects.projectWithMembersInTx(r.db, project)
	if err != nil {
		return err
	}
	if space.ArchivedAt != nil || space.BusinessFrozen || !allowed(space, flow) {
		return ErrBusinessRevision
	}
	return nil
}

func (r *BusinessWorkflowRepo) BusinessRelease(id string) (domain.BusinessRelease, error) {
	var release domain.BusinessRelease
	err := r.db.First(&release, "id = ?", id).Error
	return release, err
}

func (r *BusinessWorkflowRepo) BusinessApps(projectID string) ([]domain.BusinessApp, error) {
	var apps []domain.BusinessApp
	err := r.db.Where("project_id = ?", projectID).Order("name ASC").Find(&apps).Error
	return apps, err
}

func (r *BusinessWorkflowRepo) BusinessApp(id string) (domain.BusinessApp, error) {
	var app domain.BusinessApp
	err := r.db.First(&app, "id = ?", id).Error
	return app, err
}

func (r *BusinessWorkflowRepo) SaveBusinessApp(app domain.BusinessApp) (domain.BusinessApp, error) {
	err := r.db.Save(&app).Error
	return app, err
}

const BusinessRunsPageSize = 200

func (r *BusinessWorkflowRepo) BusinessRuns(projectID string) ([]domain.BusinessRun, error) {
	return r.BusinessRunsPage(BusinessRunQuery{ProjectIDs: []string{projectID}})
}

type BusinessRunQuery struct {
	ProjectIDs            []string
	AppID, FlowID, Status string
	TriggeredFlows        []string
	OwnerID               int64
	Todo                  bool
	Before                *domain.BusinessRun
	From, Until           time.Time
}

func (r *BusinessWorkflowRepo) BusinessRunsPage(query BusinessRunQuery) ([]domain.BusinessRun, error) {
	q := r.db.Where("project_id IN ?", query.ProjectIDs)
	releases := r.db.Model(&domain.BusinessRelease{}).Select("id").Where("project_id IN ?", query.ProjectIDs)
	if query.FlowID != "" {
		q = q.Where("release_id IN (?)", releases.Session(&gorm.Session{}).Where("flow_id = ?", query.FlowID))
	}
	if query.AppID != "" {
		if len(query.TriggeredFlows) == 0 {
			q = q.Where("app_id = ?", query.AppID)
		} else {
			q = q.Where("(app_id = ? OR (app_id = '' AND (webhook_id <> '' OR schedule_id <> '') AND release_id IN (?)))",
				query.AppID, releases.Where("number > 0 AND flow_id IN ?", query.TriggeredFlows))
		}
	}
	if query.OwnerID > 0 {
		q = q.Where("owner_id = ?", query.OwnerID)
	}
	// Conservative SQL prefilter. The HTTP projection still distinguishes
	// cancelling, returned and launch-failed tasks using the current attempt.
	if query.Status != "" {
		engineID := businessEngineIDSQL(r.db, "business_runs")
		state := "SELECT 1 FROM runs e WHERE e.id = " + engineID
		switch query.Status {
		case "failed", "queued":
			launchCondition := "launch_error = ''"
			if query.Status == "failed" {
				launchCondition = "launch_error <> ''"
			}
			q = q.Where("(EXISTS ("+state+" AND e.status = ?) OR ("+launchCondition+" AND NOT EXISTS ("+state+")))", query.Status)
		case "needs_input":
			q = q.Where("EXISTS (" + state + " AND e.status = 'cancelled')")
		case "cancelling":
			q = q.Where("EXISTS ("+state+" AND e.cancel_requested = ?)", true)
		default:
			q = q.Where("EXISTS ("+state+" AND e.status = ?)", query.Status)
		}
	}
	if query.Todo {
		engineID := businessEngineIDSQL(r.db, "business_runs")
		q = q.Where("(EXISTS (SELECT 1 FROM run_nodes n WHERE n.run_id = "+engineID+" AND n.status = ?) OR "+
			"EXISTS (SELECT 1 FROM business_decisions d WHERE d.run_id = business_runs.id AND d.attempt = business_runs.attempt AND d.action = ?))",
			"waiting_approval", "return")
	}
	if before := query.Before; before != nil {
		q = q.Where("(created_at < ? OR (created_at = ? AND id < ?))", before.CreatedAt, before.CreatedAt, before.ID)
	}
	if !query.From.IsZero() {
		q = q.Where("created_at >= ?", query.From)
	}
	if !query.Until.IsZero() {
		q = q.Where("created_at < ?", query.Until)
	}
	var runs []domain.BusinessRun
	err := q.Order("created_at DESC, id DESC").Limit(BusinessRunsPageSize).Find(&runs).Error
	return runs, err
}

func (r *BusinessWorkflowRepo) RecentBusinessFlows(project string, owner int64) ([]string, error) {
	var ids []string
	err := r.db.Table("business_runs AS b").Joins("JOIN business_releases AS r ON r.id = b.release_id").
		Where("b.project_id = ? AND b.owner_id = ? AND b.app_id <> '' AND r.number > 0", project, owner).
		Group("r.flow_id").Order("MAX(b.created_at) DESC, r.flow_id ASC").Pluck("r.flow_id", &ids).Error
	return ids, err
}

func (r *BusinessWorkflowRepo) BusinessRun(id string) (domain.BusinessRun, error) {
	var run domain.BusinessRun
	err := r.db.First(&run, "id = ?", id).Error
	return run, err
}

func (r *BusinessWorkflowRepo) ReserveBusinessRun(run domain.BusinessRun, definition domain.BusinessFlow, webhookKeyRevision int, events ...domain.BusinessAuditEvent) (domain.BusinessRun, error) {
	var saved domain.BusinessRun
	err := r.WithBusinessResources(run.ProjectID, func(resources *BusinessWorkflowRepo) error {
		// Revocation and delivery share the workspace lock. A delivery already
		// accepted has its own run and can continue after revocation.
		if run.WebhookID != "" {
			hook, err := resources.BusinessWebhook(run.WebhookID)
			if err != nil {
				return err
			}
			if hook.ProjectID != run.ProjectID || hook.ReleaseID != run.ReleaseID || hook.OwnerID != run.OwnerID {
				return gorm.ErrRecordNotFound
			}
			if hook.Disabled {
				return ErrBusinessWebhookDisabled
			}
			if hook.SecretHash == "" || hook.KeyRevision != webhookKeyRevision {
				return ErrBusinessWebhookKey
			}
		}
		var err error
		saved, err = resources.reserveBusinessRun(run, definition, events...)
		return err
	})
	return saved, err
}

// ReserveBusinessTrial commits the compiled snapshot only with a new, valid request.
func (r *BusinessWorkflowRepo) ReserveBusinessTrial(run domain.BusinessRun, release domain.BusinessRelease, allowed func(domain.Project, domain.BusinessFlow) bool) (domain.BusinessRun, error) {
	var saved domain.BusinessRun
	err := r.WithBusinessResources(run.ProjectID, func(tx *BusinessWorkflowRepo) error {
		flow, err := tx.BusinessFlow(release.FlowID)
		if err != nil {
			return err
		}
		if flow.Revision != release.Definition.Revision || flow.ProjectID != run.ProjectID {
			return ErrBusinessRevision
		}
		if err := tx.checkBusinessFlowAccess(run.ProjectID, flow, allowed); err != nil {
			return err
		}
		saved, err = tx.reserveBusinessRun(run, release.ExecutionDefinition())
		if err != nil || saved.ID != run.ID {
			return err
		}
		return tx.db.Create(&release).Error
	})
	return saved, err
}

// reserveBusinessRun is called inside the workspace transaction.
func (r *BusinessWorkflowRepo) reserveBusinessRun(run domain.BusinessRun, definition domain.BusinessFlow, events ...domain.BusinessAuditEvent) (domain.BusinessRun, error) {
	var saved domain.BusinessRun
	err := r.db.First(&saved, "request_key = ?", run.RequestKey).Error
	if err == nil {
		if saved.RequestHash != run.RequestHash {
			return saved, ErrBusinessRequestConflict
		}
		return saved, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return saved, err
	}
	if err := r.CheckBusinessResources(definition, false); err != nil {
		return saved, err
	}
	if err := r.resolveDynamicReviewers(&run, definition); err != nil {
		return saved, err
	}
	if err := r.db.Create(&run).Error; err != nil {
		return run, err
	}
	if definition.Version > 0 {
		if err := recordBusinessFlowActivity(r.db, definition.ID, run.CreatedAt); err != nil {
			return run, err
		}
	}
	for _, event := range events {
		event.Target = run.ID
		if err := r.db.Create(&event).Error; err != nil {
			return run, err
		}
	}
	return run, saveBusinessDocuments(r.db, run)
}

func (r *BusinessWorkflowRepo) WithBusinessRun(id string, work func(*domain.BusinessRun) error, events ...domain.BusinessAuditEvent) (domain.BusinessRun, error) {
	return r.WithBusinessRunTransaction(id, func(_ *BusinessWorkflowRepo, run *domain.BusinessRun) error { return work(run) }, events...)
}

func (r *BusinessWorkflowRepo) WithBusinessRunTransaction(id string, work func(*BusinessWorkflowRepo, *domain.BusinessRun) error, events ...domain.BusinessAuditEvent) (domain.BusinessRun, error) {
	var run domain.BusinessRun
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&run, "id = ?", id).Error; err != nil {
			return err
		}
		previous := run.LaunchError
		if err := work(&BusinessWorkflowRepo{db: tx}, &run); err != nil {
			return err
		}
		if previous == "" && run.LaunchError != "" {
			var release domain.BusinessRelease
			if err := tx.Select("number", "definition", "flow_id").Take(&release, "id = ?", run.ReleaseID).Error; err != nil {
				return err
			}
			if release.Number > 0 {
				if err := enqueueBusinessDelivery(tx, run.ProjectID, release.FlowID, run.ID, "", "run.failed", run.EngineID()+":launch", run.Attempt, time.Now().UTC()); err != nil {
					return err
				}
				if err := enqueueBusinessNotification(tx, domain.BusinessNotification{
					ProjectID: run.ProjectID, OwnerID: run.OwnerID, RunID: run.ID,
					Name: release.Definition.Name, Attempt: run.Attempt, Status: "failed",
					EventKey: run.EngineID() + ":launch",
				}); err != nil {
					return err
				}
			}
		}
		if err := saveBusinessDocuments(tx, run); err != nil {
			return err
		}
		if err := tx.Save(&run).Error; err != nil {
			return err
		}
		if len(events) > 0 {
			return tx.Create(&events).Error
		}
		return nil
	})
	return run, err
}

func (r *BusinessWorkflowRepo) BusinessRunReviewedBy(id string, actor int64) bool {
	var count int64
	return r.db.Model(&domain.BusinessDecision{}).Where("run_id = ? AND actor_id = ? AND applied = ?", id, actor, true).
		Count(&count).Error == nil && count > 0
}

func (r *BusinessWorkflowRepo) BusinessReviewedRuns(projects []string, actor int64) (map[string]bool, error) {
	var ids []string
	err := r.db.Table("business_decisions AS d").Joins("JOIN business_runs AS r ON r.id = d.run_id").
		Where("r.project_id IN ? AND d.actor_id = ? AND d.applied = ?", projects, actor, true).Distinct("d.run_id").Pluck("d.run_id", &ids).Error
	reviewed := make(map[string]bool, len(ids))
	for _, id := range ids {
		reviewed[id] = true
	}
	return reviewed, err
}

func (r *BusinessWorkflowRepo) BusinessDecisions(runID string) ([]domain.BusinessDecision, error) {
	var decisions []domain.BusinessDecision
	err := r.db.Where("run_id = ?", runID).Order("created_at ASC").Find(&decisions).Error
	return decisions, err
}

func (r *BusinessWorkflowRepo) BusinessDecision(id string) (domain.BusinessDecision, error) {
	var decision domain.BusinessDecision
	err := r.db.First(&decision, "id = ?", id).Error
	return decision, err
}

func (r *BusinessWorkflowRepo) ReserveBusinessDecision(decision domain.BusinessDecision, events ...domain.BusinessAuditEvent) (domain.BusinessDecision, error) {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&decision)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		for _, event := range events {
			if err := tx.Create(&event).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return decision, err
	}
	return r.BusinessDecision(decision.ID)
}

func (r *BusinessWorkflowRepo) ApplyBusinessDecision(id string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var decision domain.BusinessDecision
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&decision, "id = ?", id).Error; err != nil {
			return err
		}
		if decision.Applied {
			return nil
		}
		if decision.Action == "return" {
			var run domain.BusinessRun
			if err := tx.Select("id", "project_id", "release_id").Take(&run, "id = ?", decision.RunID).Error; err != nil {
				return err
			}
			var release domain.BusinessRelease
			if err := tx.Select("flow_id", "number").Take(&release, "id = ?", run.ReleaseID).Error; err != nil {
				return err
			}
			if release.Number > 0 {
				if err := enqueueBusinessDelivery(tx, run.ProjectID, release.FlowID, run.ID, decision.NodeID, "run.needs_input", decision.ID, decision.Attempt, time.Now().UTC()); err != nil {
					return err
				}
			}
		}
		return tx.Model(&decision).Update("applied", true).Error
	})
}

func (r *BusinessWorkflowRepo) CompileBusinessTrial(flow domain.BusinessFlow, allowed func(domain.Project, domain.BusinessFlow) bool, compile func(*BusinessWorkflowRepo, domain.BusinessFlow) (domain.WorkflowDefinition, error)) (domain.BusinessRelease, error) {
	var release domain.BusinessRelease
	err := r.WithBusinessResources(flow.ProjectID, func(resources *BusinessWorkflowRepo) error {
		var stored domain.BusinessFlow
		if err := resources.db.Take(&stored, "id = ? AND project_id = ?", flow.ID, flow.ProjectID).Error; err != nil {
			return err
		}
		if stored.Revision != flow.Revision {
			return ErrBusinessRevision
		}
		if err := resources.checkBusinessFlowAccess(flow.ProjectID, stored, allowed); err != nil {
			return err
		}
		if err := resources.CheckBusinessResources(flow, false); err != nil {
			return err
		}
		wf, err := compile(resources, flow)
		if err != nil {
			return err
		}
		release = domain.BusinessRelease{ID: wf.ID, FlowID: flow.ID, ProjectID: flow.ProjectID, Definition: flow, Workflow: wf}
		return nil
	})
	return release, err
}

func (r *BusinessWorkflowRepo) PendingBusinessDecisions() ([]domain.BusinessDecision, error) {
	return r.PendingBusinessDecisionsAfter(nil)
}

func (r *BusinessWorkflowRepo) PendingBusinessDecisionsAfter(after *domain.BusinessDecision) ([]domain.BusinessDecision, error) {
	var decisions []domain.BusinessDecision
	q := r.db.Where("applied = ?", false)
	if after != nil {
		q = q.Where("(created_at > ? OR (created_at = ? AND id > ?))", after.CreatedAt, after.CreatedAt, after.ID)
	}
	err := q.Order("created_at, id").Limit(32).Find(&decisions).Error
	return decisions, err
}

func (r *BusinessWorkflowRepo) PendingBusinessRuns() ([]domain.BusinessRun, error) {
	var runs []domain.BusinessRun
	err := r.db.Table("business_runs AS business").Select("business.*").
		Joins("LEFT JOIN runs ON runs.id = "+businessEngineIDSQL(r.db, "business")).
		Joins("LEFT JOIN projects AS workspace ON workspace.id = business.project_id").
		Where(activeBusinessWorkspace(r.db)).
		Where("runs.id IS NULL AND business.launch_error = ? AND business.launch_until <= ?", "", time.Now().UnixMilli()).Order("business.created_at ASC").Limit(16).Find(&runs).Error
	return runs, err
}

func (r *BusinessWorkflowRepo) BusinessConnections(projectID string) ([]domain.BusinessConnection, error) {
	var connections []domain.BusinessConnection
	err := r.db.Where("project_id = ?", projectID).Order("name ASC").Find(&connections).Error
	return connections, err
}

func (r *BusinessWorkflowRepo) SaveBusinessConnection(connection domain.BusinessConnection, updating bool) error {
	if !updating {
		return r.db.Create(&connection).Error
	}
	result := r.db.Model(&domain.BusinessConnection{}).
		Where("id = ? AND project_id = ?", connection.ID, connection.ProjectID).
		Select("name", "kind", "endpoint", "status_endpoint", "method", "secret", "operation", "model").
		Updates(connection)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		var count int64
		err := r.db.Model(&domain.BusinessConnection{}).
			Where("id = ? AND project_id = ?", connection.ID, connection.ProjectID).Count(&count).Error
		if err != nil {
			return err
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}
	}
	return nil
}

type BusinessReleaseOption struct {
	ID     string `json:"id"`
	FlowID string `json:"flowId"`
	Number int    `json:"number"`
}

func (r *BusinessWorkflowRepo) BusinessReleaseOptions(projectID string) ([]BusinessReleaseOption, error) {
	items := []BusinessReleaseOption{}
	err := r.db.Model(&domain.BusinessRelease{}).Select("id", "flow_id", "number").
		Where("project_id = ? AND number > 0", projectID).Order("flow_id, number DESC").Find(&items).Error
	return items, err
}

// ClaimBusinessLaunch serializes dispatch across replicas without holding a
// database connection during engine calls. The deadline also fences late results.
func (r *BusinessWorkflowRepo) ClaimBusinessLaunch(run domain.BusinessRun, now time.Time, retry bool) (int64, error) {
	deadline := now.Add(2 * time.Minute).UnixMilli()
	q := r.db.Model(&domain.BusinessRun{}).Where("id = ? AND attempt = ? AND launch_until <= ?", run.ID, run.Attempt, now.UnixMilli()).
		Where("NOT EXISTS (SELECT 1 FROM runs WHERE id = ?)", run.EngineID())
	if !retry {
		q = q.Where("launch_error = ?", "")
	}
	result := q.UpdateColumn("launch_until", deadline)
	if result.Error != nil || result.RowsAffected == 0 {
		return 0, result.Error
	}
	return deadline, nil
}

// BusinessRunListState contains the projection needed by the inbox, without
// loading engine snapshots, result bodies or the text of approval notes.
type BusinessRunListState struct {
	Execution domain.Run
	Decisions []domain.BusinessDecision
}

func (r *BusinessWorkflowRepo) BusinessRunListStates(runs []domain.BusinessRun) (map[string]*BusinessRunListState, error) {
	byID := make(map[string]*BusinessRunListState, len(runs))
	if len(runs) == 0 {
		return byID, nil
	}
	byEngine := make(map[string]*BusinessRunListState, len(runs))
	ids, engines := make([]string, 0, len(runs)), make([]string, 0, len(runs))
	for _, run := range runs {
		state := &BusinessRunListState{}
		byID[run.ID], byEngine[run.EngineID()] = state, state
		ids = append(ids, run.ID)
		engines = append(engines, run.EngineID())
	}
	var headers []runRow
	if err := r.db.Select("id", "status", "cancel_requested", "updated_at").Where("id IN ?", engines).Find(&headers).Error; err != nil {
		return nil, err
	}
	for _, row := range headers {
		state := byEngine[row.ID]
		state.Execution = runFromRow(row)
		state.Execution.Nodes = map[string]*domain.NodeRun{}
	}
	var nodes []runNodeRow
	if err := r.db.Select("run_id", "node_id", "status", "attempt", "payload").Where("run_id IN ? AND status = ?", engines, "waiting_approval").Find(&nodes).Error; err != nil {
		return nil, err
	}
	for _, row := range nodes {
		state := byEngine[row.RunID]
		if state.Execution.Nodes == nil {
			continue
		}
		var node domain.NodeRun
		if err := json.Unmarshal(row.Payload, &node); err != nil {
			return nil, err
		}
		node.NodeID, node.Status, node.Attempt = row.NodeID, row.Status, row.Attempt
		state.Execution.Nodes[row.NodeID] = &node
	}
	var decisions []domain.BusinessDecision
	if err := r.db.Select("id", "run_id", "node_id", "attempt", "actor_id", "principal_id", "partial", "action", "created_at").Where("run_id IN ?", ids).Order("created_at").Find(&decisions).Error; err != nil {
		return nil, err
	}
	for _, d := range decisions {
		state := byID[d.RunID]
		state.Decisions = append(state.Decisions, d)
	}
	return byID, nil
}

// RequestBusinessCancellation shares the locked task transaction with the audit.
// Locking the engine row first also serializes with new automatic gate decisions.
func (r *BusinessWorkflowRepo) RequestBusinessCancellation(run domain.BusinessRun) (domain.Run, bool, error) {
	runs := RunsRepo{deps: &deps{DB: r.db}}
	id := run.EngineID()
	row, err := runs.takeRunForUpdate(r.db, id)
	if err != nil {
		return domain.Run{}, false, err
	}
	if domain.TerminalRunStatus(row.Status) {
		return domain.Run{}, false, ErrBusinessRevision
	}
	var pending []domain.BusinessDecision
	if err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("run_id = ? AND attempt = ? AND applied = ?", run.ID, run.Attempt, false).Limit(1).Find(&pending).Error; err != nil {
		return domain.Run{}, false, err
	}
	if len(pending) > 0 {
		return domain.Run{}, false, ErrBusinessRevision
	}
	if row.CancelRequested {
		return domain.Run{}, false, nil
	}
	if row.Status == "queued" {
		cancelled, err := runs.CancelQueuedRun(id)
		return runFromRow(row), cancelled, err
	}
	current, err := runs.RequestRunCancel(id)
	return current, false, err
}
