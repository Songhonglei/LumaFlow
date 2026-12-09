package httpapi

import (
	"context"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

type businessMonitorHandlers struct {
	*deps
	workflow *businessWorkflowHandlers
}

func (h *businessMonitorHandlers) allowed(c *gin.Context) (string, bool) {
	if id := c.Param("id"); id != "" {
		_, ok := h.workflow.managedSpace(c, id)
		return id, ok
	}
	if !h.isPlatformAdmin(c.Request) {
		workAbort(c, 403, "需要平台管理员权限")
		return "", false
	}
	return "", true
}

func (h *businessMonitorHandlers) alerts(c *gin.Context) {
	space, ok := h.allowed(c)
	if !ok {
		return
	}
	if space == "" {
		space = c.Query("spaceId")
	}
	from, until, ok := workDateRange(c)
	if !ok {
		return
	}
	rows, err := h.repo.BusinessMonitorAlerts(repo.BusinessMonitorQuery{
		SpaceID: space, FlowID: c.Query("flowId"), FlowName: strings.TrimSpace(c.Query("flowName")), Kind: c.Query("kind"), Severity: c.Query("severity"), Status: c.Query("status"),
		After: c.Query("after"), From: from, Until: until,
	})
	if err != nil {
		workError(c, err)
		return
	}
	scan, err := h.repo.BusinessMonitorStatus()
	if err != nil {
		workError(c, err)
		return
	}
	var next string
	if len(rows) > 50 {
		rows = rows[:50]
		next = rows[49].ID
	}
	c.JSON(200, gin.H{"items": rows, "next": next, "scan": scan})
}

func (h *businessMonitorHandlers) alert(c *gin.Context) {
	space, ok := h.allowed(c)
	if !ok {
		return
	}
	if c.Request.Method != http.MethodGet && (!h.workflow.requirePlatform(c) || !workInteractive(c)) {
		return
	}
	id := c.Param("alertId")
	item, err := h.repo.BusinessMonitorAlert(space, id)
	if err != nil {
		workError(c, err)
		return
	}
	if c.Request.Method == http.MethodGet {
		history, err := h.repo.BusinessMonitorHistory(item.ProjectID, item.ID)
		if err != nil {
			workError(c, err)
			return
		}
		deliveries, err := h.repo.BusinessAlertDeliveries(item.ProjectID, item.ID)
		if err != nil {
			workError(c, err)
			return
		}
		c.JSON(200, gin.H{"alert": item, "history": history, "deliveries": deliveries})
		return
	}
	var req struct {
		Action, Note  string
		SnoozeMinutes int
	}
	if !workBind(c, &req) {
		return
	}
	req.Note = strings.TrimSpace(req.Note)
	if !slices.Contains([]string{"acknowledge", "snooze", "resolve"}, req.Action) ||
		len([]rune(req.Note)) > 500 || (req.Action == "resolve" && req.Note == "") ||
		(req.Action == "snooze" && (req.SnoozeMinutes < 1 || req.SnoozeMinutes > 43200)) {
		workAbort(c, 400, "请检查说明和静默时长，结案时须填写原因")
		return
	}
	event := domain.BusinessAuditEvent{ActorID: workActor(c).ID, ProjectID: item.ProjectID, Target: id, Action: "monitor." + req.Action, Detail: req.Note}
	if err := h.repo.HandleBusinessMonitorAlert(space, id, req.Action, req.Note, time.Duration(req.SnoozeMinutes)*time.Minute, event); err != nil {
		workError(c, err)
		return
	}
	c.Status(204)
}

func (h *businessMonitorHandlers) rules(c *gin.Context) {
	if !h.workflow.requirePlatform(c) {
		return
	}
	space := c.Param("id")
	if c.Request.Method == http.MethodGet {
		if space != "" {
			rules, err := h.repo.BusinessMonitorRules(space, false)
			if err != nil {
				workError(c, err)
				return
			}
			c.JSON(200, rules)
			return
		}
		page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
		if err != nil || page < 1 || page > 100000 {
			workAbort(c, 400, "页码无效")
			return
		}
		const pageSize = 30
		rules, defaults, hasNext, err := h.repo.BusinessMonitorRulePage(page, pageSize)
		if err != nil {
			workError(c, err)
			return
		}
		type ruleRow struct {
			domain.BusinessMonitorRule
			FlowName string `json:"flowName,omitempty"`
		}
		items := make([]ruleRow, 0, len(rules))
		names := make(map[string]string)
		for _, rule := range rules {
			if rule.FlowID != "" {
				if _, known := names[rule.FlowID]; !known {
					flow, err := h.repo.BusinessFlow(rule.FlowID)
					if err == nil && flow.ProjectID == rule.SpaceID {
						names[rule.FlowID] = flow.Name
					}
				}
			}
			items = append(items, ruleRow{rule, names[rule.FlowID]})
		}
		c.JSON(200, gin.H{"items": items, "defaults": defaults, "page": page, "hasNext": hasNext})
		return
	}
	if !workInteractive(c) {
		return
	}
	var input struct {
		SpaceID, FlowID, Kind string
		Minutes               int
		Previous              *domain.BusinessMonitorRule
	}
	if !workBind(c, &input) {
		return
	}
	rule := domain.BusinessMonitorRule{
		SpaceID: input.SpaceID, FlowID: input.FlowID, Kind: input.Kind, Minutes: input.Minutes, Enabled: true,
	}
	if space != "" {
		rule.SpaceID = space
		if input.Previous != nil && input.Previous.SpaceID != space {
			workAbort(c, 400, "请选择此空间内的规则")
			return
		}
	}
	if !validMonitorRule(rule) || (input.Previous != nil && !validMonitorRule(*input.Previous)) {
		workAbort(c, 400, "请选择有效的规则和适用范围")
		return
	}
	check := c.FullPath() == workAPI+"/platform/monitor/rules/check"
	if check {
		duplicate, err := h.repo.BusinessMonitorRuleDuplicate(rule, input.Previous)
		if err != nil {
			workError(c, err)
			return
		}
		workDuplicateCheck(c, duplicate, repo.ErrBusinessRuleDuplicate)
		return
	}
	if rule.Minutes < 1 || rule.Minutes > 1051200 {
		workAbort(c, 400, "阈值应为 1 分钟至 730 天")
		return
	}
	if rule.SpaceID != "" {
		if p, found := h.repo.Project(rule.SpaceID); !found || workState(p) != "active" {
			workAbort(c, 400, "请选择使用中的空间")
			return
		}
	}
	if rule.FlowID != "" {
		flow, err := h.repo.BusinessFlow(rule.FlowID)
		if err != nil || flow.ProjectID != rule.SpaceID {
			workAbort(c, 400, "请选择目标空间的流程")
			return
		}
	}
	event := domain.BusinessAuditEvent{ActorID: workActor(c).ID, ProjectID: rule.SpaceID, Target: rule.FlowID, Action: "monitor.rule.save", Detail: rule.Kind}
	code := http.StatusCreated
	if c.Request.Method == http.MethodPut {
		code = http.StatusOK
		if input.Previous == nil {
			input.Previous = &rule
		}
	} else {
		input.Previous = nil
	}
	saved, err := h.repo.SaveBusinessMonitorRule(rule, input.Previous, event)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(code, saved)
}

func validMonitorRule(rule domain.BusinessMonitorRule) bool {
	return (rule.SpaceID != "" || rule.FlowID == "") &&
		slices.ContainsFunc(domain.DefaultBusinessMonitorRules(), func(base domain.BusinessMonitorRule) bool { return base.Kind == rule.Kind })
}

func (h *businessMonitorHandlers) ruleStatus(c *gin.Context) {
	if !h.workflow.requirePlatform(c) || !workInteractive(c) {
		return
	}
	var input struct {
		SpaceID, FlowID, Kind string
		Enabled               *bool
	}
	if !workBind(c, &input) {
		return
	}
	rule := domain.BusinessMonitorRule{SpaceID: input.SpaceID, FlowID: input.FlowID, Kind: input.Kind}
	deleting := c.Request.Method == http.MethodDelete
	if !validMonitorRule(rule) || (!deleting && input.Enabled == nil) {
		workAbort(c, 400, "请检查规则范围和状态")
		return
	}
	action := "monitor.rule.disable"
	if deleting {
		action, input.Enabled = "monitor.rule.delete", nil
	} else if *input.Enabled {
		action = "monitor.rule.enable"
	}
	event := domain.BusinessAuditEvent{ActorID: workActor(c).ID, ProjectID: rule.SpaceID, Target: rule.FlowID, Action: action, Detail: rule.Kind}
	if err := h.repo.ChangeBusinessMonitorRuleStatus(rule, input.Enabled, event); err != nil {
		workError(c, err)
		return
	}
	c.Status(204)
}

func (h *businessMonitorHandlers) recover(ctx context.Context, gate <-chan struct{}) {
	if gate != nil {
		select {
		case <-ctx.Done():
			return
		case <-gate:
		}
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := h.repo.ScanBusinessMonitor(time.Now()); err != nil {
			log.Printf("Luma Flow monitor scan failed: %T", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
