package httpapi

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/access"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

var errWorkGovernance = errors.New("当前角色或空间状态不允许此操作")

func workGovernanceError(c *gin.Context, err error) {
	if errors.Is(err, errWorkGovernance) {
		workAbort(c, 403, err.Error())
		return
	}
	workError(c, err)
}

func workSpaceRole(space domain.Project, userID int64) string {
	return access.SpaceRole(space.OwnerID, userID, domain.ProjectMemberRole(space, userID))
}

func workState(space domain.Project) string {
	switch {
	case space.ArchivedAt != nil:
		return "archived"
	case space.BusinessFrozen:
		return "frozen"
	default:
		return "active"
	}
}

func workDesign(role string) bool {
	return access.WritableMember(role)
}

func workOwnsFlow(space domain.Project, flow domain.BusinessFlow, id int64) bool {
	role := workSpaceRole(space, id)
	return access.ManagesSpace(role) || (access.WritableMember(role) && (flow.OwnerID == id || slices.Contains(flow.AdminIDs, id) ||
		(role == domain.ProjectRoleMaintainer && flow.OwnerID == 0)))
}

func (h *businessWorkflowHandlers) flowAccess(c *gin.Context) func(domain.Project, domain.BusinessFlow) bool {
	actor, platform := workActor(c).ID, h.isPlatformAdmin(c.Request)
	return func(space domain.Project, flow domain.BusinessFlow) bool {
		return platform || workOwnsFlow(space, flow, actor)
	}
}

func (h *businessWorkflowHandlers) managedSpace(c *gin.Context, id string) (domain.Project, bool) {
	space, ok := h.space(c, id, true)
	if ok && !h.isPlatformAdmin(c.Request) && !access.ManagesSpace(workSpaceRole(space, workActor(c).ID)) {
		workAbort(c, 403, "仅空间负责人或空间管理员可操作")
		return space, false
	}
	return space, ok
}

func (h *businessWorkflowHandlers) platformSpaces(c *gin.Context) {
	if !h.requirePlatform(c) {
		return
	}
	spaces, err := h.repo.BusinessSpaces()
	if err != nil {
		workError(c, err)
		return
	}
	users := map[int64]string{}
	for _, user := range h.repo.Users() {
		users[user.ID] = user.LoginName
	}
	out := []gin.H{}
	for _, space := range spaces {
		out = append(out, gin.H{"id": space.ID, "name": space.Name, "owner": users[space.OwnerID],
			"ownerId": space.OwnerID, "state": workState(space)})
	}
	c.JSON(200, out)
}

func (h *businessWorkflowHandlers) changeSpaceState(c *gin.Context) {
	if !workInteractive(c) {
		return
	}
	actor := workActor(c).ID
	platform := h.isPlatformAdmin(c.Request)
	id, action := c.Param("id"), c.Param("action")
	event := domain.BusinessAuditEvent{ActorID: actor, Target: id, Action: "space." + action}
	err := h.repo.GovernBusinessSpace(id, event, func(space *domain.Project) error {
		role := workSpaceRole(*space, actor)
		switch action {
		case "freeze", "unfreeze":
			if space.ArchivedAt != nil || (!platform && !access.ManagesSpace(role)) {
				return errWorkGovernance
			}
			space.BusinessFrozen = action == "freeze"
		case "archive", "restore":
			if !platform && !access.ManagesSpace(role) {
				return errWorkGovernance
			}
			if action == "archive" {
				now := time.Now().UTC()
				space.ArchivedAt, space.ArchivedBy = &now, actor
			} else {
				space.ArchivedAt, space.ArchivedBy, space.BusinessFrozen = nil, 0, false
			}
		default:
			return errWorkGovernance
		}
		return nil
	})
	if err != nil {
		workGovernanceError(c, err)
		return
	}
	c.Status(204)
}

func (h *businessWorkflowHandlers) changeSpaceOwner(c *gin.Context) {
	if !workInteractive(c) {
		return
	}
	var req struct{ Login string }
	if !workBind(c, &req) {
		return
	}
	user, found := h.repo.UserByLoginName(strings.TrimSpace(req.Login))
	if !found || !h.repo.BusinessAccountEnabled(user.ID) {
		workAbort(c, 400, "请选择正常使用的账号")
		return
	}
	id, actor := c.Param("id"), workActor(c).ID
	platform := h.isPlatformAdmin(c.Request)
	err := h.repo.GovernBusinessSpace(id, domain.BusinessAuditEvent{ActorID: actor, Target: id,
		Action: "space.owner", Detail: strconv.FormatInt(user.ID, 10)}, func(space *domain.Project) error {
		reclaim := platform && space.OwnerID == 0
		if space.ArchivedAt != nil || space.BusinessFrozen || (space.OwnerID != actor && !reclaim) ||
			(!reclaim && !access.WritableMember(workSpaceRole(*space, user.ID))) {
			return errWorkGovernance
		}
		if space.OwnerID == user.ID {
			return nil
		}
		if space.OwnerID > 0 {
			space.Members = append(space.Members, domain.ProjectMember{UserID: space.OwnerID, Role: domain.ProjectRoleSpaceAdmin})
		}
		space.Members = slices.DeleteFunc(space.Members, func(member domain.ProjectMember) bool { return member.UserID == user.ID })
		space.OwnerID = user.ID
		return nil
	})
	if err != nil {
		workGovernanceError(c, err)
		return
	}
	c.Status(204)
}

func (h *businessWorkflowHandlers) removeSpaceMember(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("memberId"), 10, 64)
	if id <= 0 {
		workAbort(c, 400, "找不到该成员")
		return
	}
	h.changeSpaceMember(c, id, "")
}

func (h *businessWorkflowHandlers) changeSpaceMember(c *gin.Context, userID int64, role string) {
	if !workInteractive(c) {
		return
	}
	id, actor, platform := c.Param("id"), workActor(c).ID, h.isPlatformAdmin(c.Request)
	err := h.repo.GovernBusinessSpace(id, domain.BusinessAuditEvent{ActorID: actor, Target: strconv.FormatInt(userID, 10),
		Action: "space.member", Detail: role}, func(space *domain.Project) error {
		current := workSpaceRole(*space, userID)
		if workState(*space) != "active" || current == access.RoleOwner || (!platform && !access.ManagesMember(workSpaceRole(*space, actor), current, role)) {
			return errWorkGovernance
		}
		space.Members = slices.DeleteFunc(space.Members, func(member domain.ProjectMember) bool { return member.UserID == userID })
		if role != "" {
			space.Members = append(space.Members, domain.ProjectMember{UserID: userID, Role: role})
		}
		return nil
	})
	if err != nil {
		workGovernanceError(c, err)
		return
	}
	if role == "" {
		c.Status(204)
		return
	}
	user, _ := h.repo.User(userID)
	c.JSON(200, gin.H{"id": userID, "name": user.LoginName, "role": role})
}

func (h *businessWorkflowHandlers) changeFlowOwner(c *gin.Context) {
	flow, err := h.repo.BusinessFlow(c.Param("id"))
	if err != nil {
		workError(c, err)
		return
	}
	space, ok := h.managedSpace(c, flow.ProjectID)
	if !ok || !workInteractive(c) {
		return
	}
	var req struct{ UserID int64 }
	if !workBind(c, &req) {
		return
	}
	if !workDesign(workSpaceRole(space, req.UserID)) || !h.repo.BusinessAccountEnabled(req.UserID) {
		workAbort(c, 400, "请选择此空间内可设计流程的成员")
		return
	}
	if err := h.repo.SetBusinessFlowOwner(space.ID, flow.ID, req.UserID, workActor(c).ID); err != nil {
		workError(c, err)
		return
	}
	c.Status(204)
}

func (h *businessWorkflowHandlers) memberCandidates(c *gin.Context) {
	space, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	items := []workPerson{}
	keyword := strings.ToLower(strings.TrimSpace(c.Query("q")))
	if len([]rune(keyword)) >= 2 && workState(space) == "active" {
		for id, person := range h.workPeople() {
			if id == space.OwnerID || domain.ProjectMemberRole(space, id) != "" ||
				(!strings.Contains(strings.ToLower(person.Account), keyword) && !strings.Contains(strings.ToLower(person.Name), keyword)) {
				continue
			}
			if h.repo.BusinessAccountEnabled(id) {
				items = append(items, person)
			}
		}
		slices.SortFunc(items, func(a, b workPerson) int { return strings.Compare(a.Account, b.Account) })
		if len(items) > 20 {
			items = items[:20]
		}
	}
	c.JSON(200, items)
}

func (h *businessWorkflowHandlers) audit(c *gin.Context) {
	project := c.Param("id")
	if project == "" {
		if !h.requirePlatform(c) {
			return
		}
	} else if _, ok := h.managedSpace(c, project); !ok {
		return
	}
	if project == "" {
		project = c.Query("spaceId")
	}
	limit, paged, ok := workPageSize(c, 100)
	if !ok {
		return
	}
	from, until, ok := workDateRange(c)
	if !ok {
		return
	}
	before, err := strconv.ParseInt(c.Query("before"), 10, 64)
	if paged && c.Query("before") != "" && (err != nil || before < 1) {
		workAbort(c, 400, "分页位置无效")
		return
	}
	filter := repo.BusinessAuditFilter{
		Project: project, Action: c.Query("action"), Target: c.Query("target"),
		From: from, Until: until, Before: before, Limit: limit,
	}
	var people map[int64]workPerson
	if paged || c.Query("actor") != "" {
		people = h.workPeople()
	}
	if actor := strings.ToLower(strings.TrimSpace(c.Query("actor"))); actor != "" {
		filter.Actors = []int64{}
		for id, person := range people {
			if strconv.FormatInt(id, 10) == actor || strings.Contains(strings.ToLower(person.Name), actor) ||
				strings.Contains(strings.ToLower(person.Account), actor) {
				filter.Actors = append(filter.Actors, id)
			}
		}
		if id, err := strconv.ParseInt(actor, 10, 64); err == nil && id > 0 {
			filter.Actors = append(filter.Actors, id)
		}
	}
	if paged {
		filter.Limit++
	}
	events, err := h.repo.BusinessAudit(filter)
	if err != nil {
		workError(c, err)
		return
	}
	if !paged {
		c.JSON(200, events)
		return
	}
	var next string
	if len(events) > limit {
		events = events[:limit]
		next = strconv.FormatInt(events[len(events)-1].ID, 10)
	}
	type auditRow struct {
		domain.BusinessAuditEvent
		Actor workPerson `json:"actor"`
	}
	items := make([]auditRow, 0, len(events))
	for _, event := range events {
		items = append(items, auditRow{event, people[event.ActorID]})
	}
	c.JSON(200, gin.H{"items": items, "next": next})
}

type userDependencies struct {
	Spaces    []string `json:"spaces"`
	Flows     []string `json:"flows"`
	Approvals []string `json:"approvals"`
	Triggers  []string `json:"triggers"`
}

func (h *businessWorkflowHandlers) memberDependencies(c *gin.Context) {
	space, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(c.Param("memberId"), 10, 64)
	if workSpaceRole(space, id) == "" {
		workAbort(c, 404, "找不到该成员")
		return
	}
	h.respondUserDependencies(c, id, []domain.Project{space})
}

func (h *businessWorkflowHandlers) platformUserDependencies(c *gin.Context) {
	if !h.requirePlatform(c) {
		return
	}
	spaces, err := h.repo.BusinessSpaces()
	if err != nil {
		workError(c, err)
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	h.respondUserDependencies(c, id, spaces)
}

func (h *businessWorkflowHandlers) respondUserDependencies(c *gin.Context, user int64, spaces []domain.Project) {
	out := userDependencies{}
	if user <= 0 {
		workAbort(c, 404, "找不到该账号")
		return
	}
	for _, space := range spaces {
		if space.OwnerID == user {
			out.Spaces = append(out.Spaces, space.Name)
		}
		flows, err := h.repo.BusinessFlows(space.ID)
		if err != nil {
			workError(c, err)
			return
		}
		for _, flow := range flows {
			if flow.OwnerID == user {
				out.Flows = append(out.Flows, space.Name+" / "+flow.Name)
			}
		}
		approvals, err := h.pendingSpaceApprovals(space.ID)
		if err != nil {
			workError(c, err)
			return
		}
		for _, item := range approvals {
			if item["assigneeId"] == user {
				out.Approvals = append(out.Approvals, space.Name+" / "+item["name"].(string)+" / "+item["nodeName"].(string))
			}
		}
		hooks, err := h.repo.BusinessWebhooks(space.ID)
		if err != nil {
			workError(c, err)
			return
		}
		for _, hook := range hooks {
			if hook.OwnerID == user && !hook.Disabled {
				out.Triggers = append(out.Triggers, space.Name+" / "+hook.Name)
			}
		}
		schedules, err := h.repo.BusinessSchedules(space.ID)
		if err != nil {
			workError(c, err)
			return
		}
		for _, schedule := range schedules {
			if schedule.OwnerID == user && !schedule.Disabled {
				out.Triggers = append(out.Triggers, space.Name+" / "+schedule.Name)
			}
		}
	}
	c.JSON(200, out)
}
