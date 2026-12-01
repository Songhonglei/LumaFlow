package httpapi

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (h *businessWorkflowHandlers) listRunNotifications(c *gin.Context) {
	project, ok := h.space(c, c.Param("id"), false)
	if !ok {
		return
	}
	var after uint64
	cursor, replay := c.GetQuery("after")
	if replay {
		var err error
		after, err = strconv.ParseUint(cursor, 10, 64)
		if err != nil {
			workAbort(c, 400, "请提供有效的通知游标")
			return
		}
	}
	items, err := h.repo.BusinessNotifications(project.ID, workActor(c).ID, after, replay)
	if err != nil {
		workError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, items)
}

func (h *businessWorkflowHandlers) readRunNotification(c *gin.Context) {
	project, ok := h.space(c, c.Param("id"), false)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("noticeId"), 10, 64)
	if err != nil {
		workAbort(c, 404, "未找到通知")
		return
	}
	if err := h.repo.ReadBusinessNotification(project.ID, workActor(c).ID, id); err != nil {
		workError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
