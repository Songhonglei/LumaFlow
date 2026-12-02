package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"agentflow/internal/business"
	"agentflow/internal/cronexpr"
	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (h *businessWorkflowHandlers) listSchedules(c *gin.Context) {
	p, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	schedules, err := h.repo.BusinessSchedules(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(http.StatusOK, schedules)
}

func (h *businessWorkflowHandlers) createSchedule(c *gin.Context) {
	p, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	actor := workActor(c)
	if !h.canStartAs(p, actor.ID) {
		workAbort(c, 403, "请由当前空间的流程负责人创建定时触发")
		return
	}
	var req struct {
		Name, ReleaseID, Cron, TimeZone string
		Input                           map[string]any
	}
	if !workBind(c, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Cron = strings.Join(strings.Fields(req.Cron), " ")
	if req.Name == "" || utf8.RuneCountInString(req.Name) > 100 || len(req.Cron) > 100 || req.TimeZone == "" || req.TimeZone == "Local" || len(req.TimeZone) > 100 {
		workAbort(c, 400, "请检查名称、执行时间和时区")
		return
	}
	next, err := nextBusinessSchedule(req.Cron, req.TimeZone, time.Now())
	if err != nil {
		workAbort(c, 400, err.Error())
		return
	}
	release, err := h.repo.BusinessRelease(req.ReleaseID)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && (release.Number < 1 || release.ProjectID != p.ID)) {
		workAbort(c, 400, "请选择当前空间已发布的流程")
		return
	}
	if err != nil {
		workError(c, err)
		return
	}
	for _, node := range release.ExecutionDefinition().Nodes {
		if node.Type == "approval" && node.Assignee == actor.ID {
			workAbort(c, 400, "请先为该流程指定其他审批人并发布。定时触发创建者是任务发起人")
			return
		}
	}
	input, err := business.ValidateInput(release.Definition, req.Input)
	if err != nil {
		workAbort(c, 400, err.Error())
		return
	}
	input, docs := business.SeparateDocuments(input)
	if len(docs) > 0 {
		workAbort(c, 400, "定时触发不能保存合同原件，请使用工作台或 Webhook 发起")
		return
	}
	schedule := domain.BusinessSchedule{
		ID: uuid.NewString(), ProjectID: p.ID, OwnerID: actor.ID, Name: req.Name, ReleaseID: release.ID,
		FlowName: release.Definition.Name, Version: release.Number, Cron: req.Cron, TimeZone: req.TimeZone,
		Input: input, NextAt: next,
	}
	if err := h.repo.CreateBusinessSchedule(&schedule); err != nil {
		workError(c, err)
		return
	}
	c.JSON(http.StatusCreated, schedule)
}

func (h *businessWorkflowHandlers) changeScheduleStatus(c *gin.Context) {
	p, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	enabled := c.FullPath() == workAPI+"/spaces/:id/schedules/:scheduleId/enable"
	id := c.Param("scheduleId")
	var next time.Time
	if enabled {
		saved, err := h.repo.BusinessSchedule(p.ID, id)
		if err != nil {
			workError(c, err)
			return
		}
		if _, exists := h.repo.User(saved.OwnerID); !exists || !h.repo.BusinessAccountEnabled(saved.OwnerID) || !h.canStartAs(p, saved.OwnerID) {
			workError(c, repo.ErrBusinessRevision)
			return
		}
		next, err = nextBusinessSchedule(saved.Cron, saved.TimeZone, time.Now())
		if err != nil {
			workAbort(c, 400, err.Error())
			return
		}
	}
	if err := h.repo.SetBusinessScheduleEnabled(p.ID, id, enabled, next); err != nil {
		workError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func nextBusinessSchedule(cron, timeZone string, after time.Time) (time.Time, error) {
	location, err := time.LoadLocation(timeZone)
	if err != nil {
		return time.Time{}, errors.New("请输入有效的时区，例如 Asia/Shanghai")
	}
	return cronexpr.NextIn(cron, after, location)
}

func (h *businessWorkflowHandlers) dispatchBusinessSchedules(now time.Time) {
	schedules, err := h.repo.DueBusinessSchedules(now)
	if err != nil {
		log.Printf("Luma Flow schedule scan failed: %T", err)
		return
	}
	for _, schedule := range schedules {
		// After downtime only the oldest unprocessed occurrence is dispatched.
		// Advance from now so an overdue schedule cannot flood the workbench.
		next, err := nextBusinessSchedule(schedule.Cron, schedule.TimeZone, now)
		blocked := ""
		if err != nil {
			blocked = "执行时间无效，定时触发已停用"
		}
		p, found := h.repo.Project(schedule.ProjectID)
		_, ownerExists := h.repo.User(schedule.OwnerID)
		if found && (p.BusinessFrozen || p.ArchivedAt != nil) {
			continue
		}
		if blocked == "" && (!found || p.ArchivedAt != nil || !ownerExists || !h.repo.BusinessAccountEnabled(schedule.OwnerID) || !h.canStartAs(p, schedule.OwnerID)) {
			blocked = "发起人已失去工作空间权限"
		}
		release, err := h.repo.BusinessRelease(schedule.ReleaseID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			blocked = "绑定的流程版本不可用"
		} else if err != nil {
			continue
		}
		payload, _ := json.Marshal(schedule.Input)
		key := "schedule/" + schedule.ID + "/" + schedule.NextAt.UTC().Format(time.RFC3339)
		run, err := h.repo.ClaimBusinessSchedule(schedule, next, domain.BusinessRun{
			ID: uuid.NewString(), ProjectID: schedule.ProjectID, ScheduleID: schedule.ID,
			ReleaseID: schedule.ReleaseID, OwnerID: schedule.OwnerID, Attempt: 1, Input: schedule.Input,
			RequestKey: workHash(key), RequestHash: workHash(schedule.ReleaseID + ":" + string(payload)),
		}, release.ExecutionDefinition(), blocked)
		if err != nil {
			log.Printf("Luma Flow schedule %s dispatch failed: %T", schedule.ID, err)
		} else if run.ID != "" {
			_, _ = h.launchBusinessRun(run.ID, false)
		}
	}
}
