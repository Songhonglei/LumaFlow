package httpapi

import (
	"mime"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (h *businessWorkflowHandlers) downloadBusinessDocument(c *gin.Context) {
	run, _, ok := h.visibleRun(c, c.Param("id"))
	if !ok {
		return
	}
	attempt, err := strconv.Atoi(c.Query("attempt"))
	if err != nil || attempt < 1 || attempt > run.Attempt {
		workAbort(c, 404, "未找到该次提交的原件")
		return
	}
	doc, err := h.repo.BusinessDocument(run.ID, attempt, c.Param("field"))
	if err != nil {
		workError(c, err)
		return
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": doc.Name}))
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "sandbox")
	c.Data(200, "application/octet-stream", doc.Data)
}
