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
	c.Header("Cache-Control", "no-store")
	size, paged, ok := workPageSize(c, 50)
	if !ok {
		return
	}
	if paged {
		var before uint64
		if value := c.Query("before"); value != "" {
			var err error
			before, err = strconv.ParseUint(value, 10, 64)
			if err != nil || before == 0 {
				workAbort(c, 400, "分页位置无效")
				return
			}
		}
		items, unread, err := h.repo.BusinessNotificationPage(project.ID, workActor(c).ID, before, c.Query("unread") == "true", size+1)
		if err != nil {
			workError(c, err)
			return
		}
		var next string
		if len(items) > size {
			items = items[:size]
			next = strconv.FormatUint(items[len(items)-1].ID, 10)
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "next": next, "unread": unread})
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

func (h *businessWorkflowHandlers) readAllRunNotifications(c *gin.Context) {
	project, ok := h.space(c, c.Param("id"), false)
	if !ok {
		return
	}
	if err := h.repo.ReadAllBusinessNotifications(project.ID, workActor(c).ID); err != nil {
		workError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
