package httpapi

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"agentflow/internal/access"
	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

func workSpaceView(p domain.Project, role string, platform bool) gin.H {
	// Platform management is independent of the stored space roster.
	if role == "" && platform {
		role = access.RoleAdmin
	}
	return gin.H{"id": p.ID, "name": p.Name, "role": role, "manage": platform || access.ManagesSpace(role),
		"design": platform || workDesign(role), "state": workState(p), "joinOpen": p.BusinessJoinOpen}
}

func (h *businessWorkflowHandlers) joinableSpaces(c *gin.Context) {
	result := []gin.H{}
	for _, space := range h.repo.Projects() {
		if workState(space) == "active" && space.BusinessJoinOpen && workSpaceRole(space, workActor(c).ID) == "" {
			result = append(result, gin.H{"id": space.ID, "name": space.Name})
		}
	}
	c.JSON(200, result)
}

func (h *businessWorkflowHandlers) joinSpace(c *gin.Context) {
	if !workInteractive(c) {
		return
	}
	id, actor := c.Param("id"), workActor(c).ID
	err := h.repo.GovernBusinessSpace(id, domain.BusinessAuditEvent{ActorID: actor, Target: strconv.FormatInt(actor, 10),
		Action: "space.join"}, func(space *domain.Project) error {
		if workState(*space) != "active" || !space.BusinessJoinOpen {
			return errWorkGovernance
		}
		if workSpaceRole(*space, actor) != "" {
			return errWorkAlreadyJoined
		}
		space.Members = append(space.Members, domain.ProjectMember{UserID: actor, Role: access.RoleMember})
		return nil
	})
	if err != nil && !errors.Is(err, errWorkAlreadyJoined) {
		workGovernanceError(c, err)
		return
	}
	c.Status(204)
}

var errWorkAlreadyJoined = errors.New("already a member")

func (h *businessWorkflowHandlers) saveSpaceSettings(c *gin.Context) {
	space, ok := h.managedSpace(c, c.Param("id"))
	if !ok || !workInteractive(c) {
		return
	}
	var req struct {
		Name     string
		JoinOpen bool
	}
	if !workBind(c, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if !workName(req.Name) {
		workAbort(c, 400, "请填写空间名称")
		return
	}
	actor, platform := workActor(c).ID, h.isPlatformAdmin(c.Request)
	err := h.repo.GovernBusinessSpace(space.ID, domain.BusinessAuditEvent{ActorID: actor, Target: space.ID,
		Action: "space.settings"}, func(current *domain.Project) error {
		if workState(*current) != "active" || (!platform && !access.ManagesSpace(workSpaceRole(*current, actor))) {
			return errWorkGovernance
		}
		current.Name, current.BusinessJoinOpen = req.Name, req.JoinOpen
		return nil
	})
	if err != nil {
		workGovernanceError(c, err)
		return
	}
	c.Status(204)
}

func (h *businessWorkflowHandlers) editableFlow(c *gin.Context) (domain.Project, domain.BusinessFlow, bool) {
	flow, err := h.repo.BusinessFlow(c.Param("id"))
	if err != nil {
		workError(c, err)
		return domain.Project{}, flow, false
	}
	space, ok := h.space(c, flow.ProjectID, true)
	if !ok {
		return space, flow, false
	}
	if !h.flowAccess(c)(space, flow) {
		workAbort(c, 403, "没有此流程的管理权限")
		return space, flow, false
	}
	return space, flow, true
}

func (h *businessWorkflowHandlers) flowAdmins(c *gin.Context) {
	space, flow, ok := h.editableFlow(c)
	if !ok {
		return
	}
	candidates := []gin.H{}
	for _, user := range h.repo.Users() {
		if access.WritableMember(workSpaceRole(space, user.ID)) && h.repo.BusinessAccountEnabled(user.ID) {
			candidates = append(candidates, gin.H{"id": user.ID, "name": user.LoginName})
		}
	}
	c.JSON(200, gin.H{"ownerId": flow.OwnerID, "adminIds": flow.AdminIDs, "candidates": candidates})
}

func (h *businessWorkflowHandlers) saveFlowAdmins(c *gin.Context) {
	space, flow, ok := h.editableFlow(c)
	if !ok || !workInteractive(c) {
		return
	}
	var req struct{ AdminIDs, ExpectedAdminIDs *[]int64 }
	if !workBind(c, &req) {
		return
	}
	if req.AdminIDs == nil || req.ExpectedAdminIDs == nil || len(*req.AdminIDs) > 100 || len(*req.ExpectedAdminIDs) > 100 {
		workAbort(c, 400, "请选择最多 100 名流程管理员")
		return
	}
	ids := slices.Clone(*req.AdminIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	actor, allowed := workActor(c).ID, h.flowAccess(c)
	err := h.repo.SetBusinessFlowAdmins(space.ID, flow.ID, actor, ids, *req.ExpectedAdminIDs, allowed)
	if err != nil {
		if errors.Is(err, repo.ErrBusinessFlowAdmin) {
			workAbort(c, 400, "请选择当前空间内可用的成员")
			return
		}
		workError(c, err)
		return
	}
	c.Status(204)
}
