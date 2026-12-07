package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"time"

	"agentflow/internal/domain"
	"github.com/gin-gonic/gin"
)

type businessAgentHandlers struct{ *deps }

const workAgentKey = "lumaAgentCredential"

func workTokenOrigin(c *gin.Context) bool {
	origin, err := url.Parse(c.GetHeader("Origin"))
	return err == nil && (origin.Scheme == "https" || origin.Scheme == "http") && strings.EqualFold(origin.Host, c.Request.Host)
}

func (h *businessAgentHandlers) createAgentToken(tokens *tokenHandlers) gin.HandlerFunc {
	return func(c *gin.Context) {
		// The management endpoint creates scoped credentials only.
		c.Set("requireWorkScope", true)
		tokens.authTokens(c)
	}
}

func (h *businessAgentHandlers) checkAgentCredential(c *gin.Context) bool {
	raw, ok := bearerToken(c.Request)
	if !ok || !strings.HasPrefix(raw, "lfp_") {
		return true
	}
	sum := sha256.Sum256([]byte(raw))
	token, ok := h.repo.ActiveAPITokenByHash(hex.EncodeToString(sum[:]), time.Now().UTC())
	if !ok || token.WorkScope == "" || token.UserID != workActor(c).ID {
		workAbort(c, 401, "Agent Token 已失效")
		return false
	}
	space, ok := h.repo.Project(token.WorkSpaceID)
	if !ok || space.ArchivedAt != nil || workSpaceRole(space, token.UserID) == "" {
		workAbort(c, 403, "Agent Token 的空间权限已失效")
		return false
	}
	var allowed string
	switch c.Request.Method {
	case http.MethodGet:
		switch c.FullPath() {
		case workAPI + "/agent", workAPI + "/spaces", workAPI + "/apps", workAPI + "/apps/:id/workflows", workAPI + "/runs",
			workAPI + "/runs/:id", workAPI + "/runs/:id/evidence/:artifact", workAPI + "/runs/:id/documents/:field", workAPI + "/spaces/:id/inbox":
			allowed = "read"
		}
	case http.MethodPost:
		switch c.FullPath() {
		case workAPI + "/runs", workAPI + "/runs/:id/resubmit":
			allowed = "submit"
		case workAPI + "/runs/:id/decision":
			allowed = "approve"
		}
	}
	if allowed == "" || (allowed != "read" && token.WorkScope != allowed) {
		workAbort(c, 403, "Agent Token 未授权此操作")
		return false
	}
	c.Set(workAgentKey, token)
	return true
}

func workAgentCredential(c *gin.Context) (domain.APIToken, bool) {
	raw, _ := c.Get(workAgentKey)
	token, ok := raw.(domain.APIToken)
	return token, ok
}

func checkAgentSpace(c *gin.Context, space string) bool {
	if token, ok := workAgentCredential(c); ok && token.WorkSpaceID != space {
		workAbort(c, 403, "Agent Token 未授权此空间")
		return false
	}
	return true
}

func (h *businessAgentHandlers) agentIdentity(c *gin.Context) {
	actor := workActor(c)
	data := gin.H{"id": actor.ID, "account": actor.LoginName}
	if token, ok := workAgentCredential(c); ok {
		data["spaceId"], data["scope"], data["credentialId"] = token.WorkSpaceID, token.WorkScope, token.ID
	} else {
		data["scope"] = "personal"
	}
	c.JSON(200, data)
}
