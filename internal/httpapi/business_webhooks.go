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

type workWebhookView struct {
	domain.BusinessWebhook
	HasKey bool `json:"hasKey"`
}

func webhookView(hook domain.BusinessWebhook) workWebhookView {
	return workWebhookView{hook, hook.SecretHash != ""}
}

func newWebhookKey() (token, hash, hint string) {
	token = "lfwh_" + rand.Text()
	return token, workHash(token), token[:9] + "…" + token[len(token)-4:]
}

func sendWebhookKey(c *gin.Context, status int, hook domain.BusinessWebhook, token string) {
	c.Header("Cache-Control", "no-store")
	c.JSON(status, struct {
		workWebhookView
		Token string `json:"token,omitempty"`
	}{webhookView(hook), token})
}

func (h *businessWorkflowHandlers) listWebhooks(c *gin.Context) {
	p, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	hooks, err := h.repo.BusinessWebhooks(p.ID)
	if err != nil {
		workError(c, err)
		return
	}
	views := make([]workWebhookView, 0, len(hooks))
	for _, hook := range hooks {
		views = append(views, webhookView(hook))
	}
	c.JSON(http.StatusOK, views)
}

func (h *businessWorkflowHandlers) webhookDetails(c *gin.Context) {
	project, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	hook, err := h.repo.BusinessWebhook(c.Param("hookId"))
	if err != nil {
		workError(c, err)
		return
	}
	if hook.ProjectID != project.ID {
		workError(c, gorm.ErrRecordNotFound)
		return
	}
	release, err := h.repo.BusinessRelease(hook.ReleaseID)
	if err != nil {
		workError(c, err)
		return
	}
	fields := release.Definition.Fields
	if fields == nil {
		fields = []domain.BusinessField{}
	}
	c.JSON(http.StatusOK, struct {
		workWebhookView
		Fields []domain.BusinessField `json:"fields"`
	}{webhookView(hook), fields})
}

func (h *businessWorkflowHandlers) createWebhook(c *gin.Context) {
	p, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	actor := workActor(c)
	if !h.canStartAs(p, actor.ID) {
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
	for _, node := range release.ExecutionDefinition().Nodes {
		if node.Type == "approval" && node.Assignee == actor.ID {
			workAbort(c, http.StatusBadRequest, "请先为该流程指定其他审批人并发布。Webhook 创建者是任务发起人，不能审批自己的任务")
			return
		}
	}
	token, hash, hint := newWebhookKey()
	hook := domain.BusinessWebhook{
		ID: uuid.NewString(), ProjectID: p.ID, Name: name, OwnerID: actor.ID,
		ReleaseID: release.ID, FlowName: release.Definition.Name, Version: release.Number,
		SecretHash: hash, KeyHint: hint, KeyRevision: 1,
	}
	if err := h.repo.CreateBusinessWebhook(&hook); err != nil {
		workError(c, err)
		return
	}
	sendWebhookKey(c, http.StatusCreated, hook, token)
}

func (h *businessWorkflowHandlers) changeWebhookKey(c *gin.Context) {
	project, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	var req struct {
		Action   string `json:"action"`
		Revision *int   `json:"revision"`
	}
	if !workBind(c, &req) {
		return
	}
	if req.Revision == nil || *req.Revision < 0 || (req.Action != "issue" && req.Action != "revoke") {
		workAbort(c, http.StatusBadRequest, "请选择密钥操作并提供当前版本")
		return
	}
	var token, hash, hint string
	if req.Action == "issue" {
		token, hash, hint = newWebhookKey()
	}
	hook, err := h.repo.SetBusinessWebhookKey(project.ID, c.Param("hookId"), *req.Revision, hash, hint)
	if err != nil {
		workError(c, err)
		return
	}
	sendWebhookKey(c, http.StatusOK, hook, token)
}

func (h *businessWorkflowHandlers) disableWebhook(c *gin.Context) {
	p, ok := h.managedSpace(c, c.Param("id"))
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
	if found && p.BusinessFrozen {
		workAbort(c, 409, "工作空间已冻结")
		return
	}
	if !found || p.ArchivedAt != nil || !creatorExists || !h.repo.BusinessAccountEnabled(hook.OwnerID) || !h.canStartAs(p, hook.OwnerID) {
		workAbort(c, http.StatusForbidden, "Webhook 创建者已失去空间权限，请联系流程负责人")
		return
	}
	release, err := h.repo.BusinessRelease(hook.ReleaseID)
	if err != nil {
		workError(c, err)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, workRequestLimit(c)))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		workRequestTooLarge(c)
		return
	}
	var req struct {
		Input map[string]any `json:"input"`
	}
	if err != nil || json.Unmarshal(body, &req) != nil || req.Input == nil {
		workAbort(c, http.StatusBadRequest, "请提交包含 input 对象的 JSON")
		return
	}
	if run, ok := h.acceptBusinessRun(c, "", release, hook.OwnerID, req.Input, &hook); ok {
		c.JSON(http.StatusAccepted, gin.H{"id": run.ID})
	}
}
