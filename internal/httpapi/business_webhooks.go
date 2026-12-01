package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// This delivery route uses a Webhook credential instead of a platform session.
const workWebhookRoute = workAPI + "/webhooks/:id"

func (h *businessWorkflowHandlers) listWebhooks(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	hooks, err := h.repo.BusinessWebhooks(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	c.JSON(http.StatusOK, hooks)
}

func (h *businessWorkflowHandlers) createWebhook(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	actor := workActor(c)
	if !p.HasWritableMember(actor.ID) {
		workAbort(c, http.StatusForbidden, "请由当前空间的流程负责人创建 Webhook")
		return
	}
	var req struct {
		Name      string `json:"name"`
		ReleaseID string `json:"releaseId"`
	}
	if !workBind(c, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		workAbort(c, http.StatusBadRequest, "请输入 1 到 100 个字的名称")
		return
	}
	release, err := h.repo.BusinessRelease(req.ReleaseID)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && (release.Number < 1 || release.ProjectID != p.ID)) {
		workAbort(c, http.StatusBadRequest, "请选择当前空间已发布的流程")
		return
	}
	if err != nil {
		workError(c, err)
		return
	}
	for _, node := range release.Definition.Nodes {
		if node.Type == "approval" && node.Assignee == actor.ID {
			workAbort(c, http.StatusBadRequest, "请先为该流程指定其他审批人并发布。Webhook 创建者是任务发起人，不能审批自己的任务")
			return
		}
	}
	token := "lfwh_" + rand.Text()
	hook := domain.BusinessWebhook{
		ID: uuid.NewString(), ProjectID: p.ID, Name: name, OwnerID: actor.ID,
		ReleaseID: release.ID, FlowName: release.Definition.Name, Version: release.Number, SecretHash: workHash(token),
	}
	if err := h.repo.CreateBusinessWebhook(&hook); err != nil {
		workError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, struct {
		domain.BusinessWebhook
		Token string `json:"token"`
	}{hook, token})
}

func (h *businessWorkflowHandlers) disableWebhook(c *gin.Context) {
	p, ok := h.space(c, c.Param("id"), true)
	if !ok {
		return
	}
	if err := h.repo.DisableBusinessWebhook(p.ID, c.Param("hookId")); err != nil {
		workError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *businessWorkflowHandlers) deliverWebhook(c *gin.Context) {
	token, ok := bearerToken(c.Request)
	if !ok || !strings.HasPrefix(token, "lfwh_") || len(token) > 100 {
		workAbort(c, http.StatusUnauthorized, "Webhook 密钥无效")
		return
	}
	hook, err := h.repo.BusinessWebhook(c.Param("id"))
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		workError(c, err)
		return
	}
	if subtle.ConstantTimeCompare([]byte(workHash(token)), []byte(hook.SecretHash)) != 1 {
		workAbort(c, http.StatusUnauthorized, "Webhook 密钥无效")
		return
	}
	if hook.Disabled {
		workError(c, repo.ErrBusinessWebhookDisabled)
		return
	}
	p, found := h.repo.Project(hook.ProjectID)
	_, creatorExists := h.repo.User(hook.OwnerID)
	if !found || p.ArchivedAt != nil || !creatorExists || !p.HasWritableMember(hook.OwnerID) {
		workAbort(c, http.StatusForbidden, "Webhook 创建者已失去空间权限，请联系流程负责人")
		return
	}
	release, err := h.repo.BusinessRelease(hook.ReleaseID)
	if err != nil {
		workError(c, err)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 180*1024))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		workAbort(c, http.StatusRequestEntityTooLarge, "Webhook 请求不能超过 180 KiB")
		return
	}
	var req struct {
		Input map[string]any `json:"input"`
	}
	if err != nil || json.Unmarshal(body, &req) != nil || req.Input == nil {
		workAbort(c, http.StatusBadRequest, "请提交包含 input 对象的 JSON")
		return
	}
	if run, ok := h.acceptBusinessRun(c, "", hook.ID, release, hook.OwnerID, req.Input); ok {
		c.JSON(http.StatusAccepted, gin.H{"id": run.ID})
	}
}
