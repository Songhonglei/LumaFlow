package httpapi

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/mail"
	"regexp"
	"strconv"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

func profileView(id int64, login string, profile domain.BusinessUserProfile) gin.H {
	name := profile.DisplayName
	if name == "" {
		name = login
	}
	return gin.H{"id": id, "name": login, "displayName": name, "email": profile.Email,
		"avatar": profile.Avatar, "disabled": profile.Disabled}
}

func (h *businessWorkflowHandlers) profile(c *gin.Context) {
	actor := workActor(c)
	profile, err := h.repo.BusinessProfile(actor.ID)
	if err != nil {
		workError(c, err)
		return
	}
	out := profileView(actor.ID, actor.LoginName, profile)
	out["hasPassword"] = h.repo.HasLocalPassword(actor.ID)
	out["platformAdmin"] = h.isPlatformAdmin(c.Request)
	superAdmin := repo.IsBusinessSuperAdmin(actor.LoginName)
	out["superAdmin"] = superAdmin
	if superAdmin {
		out["workEmail"], out["workMobile"] = profile.WorkEmail, profile.WorkMobile
	}
	out["canCreateSpace"] = h.canCreateSpace(c)
	c.JSON(200, out)
}

func (h *businessWorkflowHandlers) saveProfile(c *gin.Context) {
	if !workInteractive(c) {
		return
	}
	if h.saveAccountProfile(c, workActor(c).ID) {
		h.profile(c)
	}
}

func (h *businessWorkflowHandlers) saveAccountProfile(c *gin.Context, id int64) bool {
	var profile domain.BusinessUserProfile
	if !workBind(c, &profile) {
		return false
	}
	profile.DisplayName = strings.TrimSpace(profile.DisplayName)
	profile.Email = strings.TrimSpace(profile.Email)
	address, err := mail.ParseAddress(profile.Email)
	if !workName(profile.DisplayName) || (profile.Email != "" &&
		(err != nil || address.Address != profile.Email || len(profile.Email) > 254)) {
		workAbort(c, 400, "请检查名称和邮箱格式")
		return false
	}
	if !validWorkAvatar(profile.Avatar) {
		workAbort(c, 400, "头像须为 PNG 或 JPEG，最大 128 KiB，宽高各不超过 512 像素")
		return false
	}
	profile.UserID = id
	if err := h.repo.SaveBusinessProfile(profile, workActor(c).ID); err != nil {
		workError(c, err)
		return false
	}
	return true
}

func validWorkAvatar(value string) bool {
	if value == "" {
		return true
	}
	prefix, encoded, ok := strings.Cut(value, ",")
	if !ok || (prefix != "data:image/png;base64" && prefix != "data:image/jpeg;base64") ||
		len(encoded) > base64.StdEncoding.EncodedLen(128<<10) {
		return false
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > 128<<10 {
		return false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Width > 512 || cfg.Height < 1 || cfg.Height > 512 ||
		prefix != "data:image/"+format+";base64" {
		return false
	}
	_, _, err = image.Decode(bytes.NewReader(data))
	return err == nil
}

func workInteractive(c *gin.Context) bool {
	if _, token := bearerToken(c.Request); token {
		workAbort(c, 403, "请在工作台登录后操作")
		return false
	}
	return true
}

func (h *businessWorkflowHandlers) changeOwnPassword(c *gin.Context) {
	if !workInteractive(c) {
		return
	}
	if !h.allowPasswordAttempt(c.RemoteIP()) {
		workAbort(c, 429, "尝试次数过多，请稍后再试")
		return
	}
	h.changePassword(c, workActor(c).ID)
}

func (h *businessWorkflowHandlers) changePassword(c *gin.Context, userID int64) {
	var req struct{ CurrentPassword, NewPassword, ConfirmPassword string }
	if !workBind(c, &req) {
		return
	}
	if req.NewPassword != req.ConfirmPassword {
		workAbort(c, 400, "两次输入的密码不一致")
		return
	}
	if len(req.NewPassword) < 10 || len(req.NewPassword) > repo.MaxPasswordLength || len(req.CurrentPassword) > repo.MaxPasswordLength {
		workAbort(c, 400, "新密码需为 10–72 字节")
		return
	}
	if !h.repo.HasLocalPassword(userID) {
		workAbort(c, 400, "此账号由外部登录系统管理")
		return
	}
	if err := h.repo.ChangeBusinessPassword(userID, workActor(c).ID, req.CurrentPassword, req.NewPassword); err != nil {
		if errors.Is(err, repo.ErrCurrentPassword) {
			workAbort(c, 400, err.Error())
			return
		}
		workError(c, err)
		return
	}
	if userID == workActor(c).ID {
		(&authHandlers{deps: h.deps}).clearAuthCookie(c.Writer, c.Request)
	}
	c.Status(204)
}

func (h *businessWorkflowHandlers) requirePlatform(c *gin.Context) bool {
	if h.isPlatformAdmin(c.Request) {
		return true
	}
	workAbort(c, 403, "仅平台管理员可操作")
	return false
}

func (h *businessWorkflowHandlers) platformUsers(c *gin.Context) {
	if !h.requirePlatform(c) {
		return
	}
	accounts, err := h.repo.ListPlatformAccounts()
	if err != nil {
		workError(c, err)
		return
	}
	ids := make([]int64, 0, len(accounts))
	for _, account := range accounts {
		ids = append(ids, account.UserID)
	}
	profiles, err := h.repo.BusinessProfiles(ids)
	if err != nil {
		workError(c, err)
		return
	}
	out := make([]gin.H, 0, len(accounts))
	for _, account := range accounts {
		profile := profiles[account.UserID]
		user := profileView(account.UserID, account.LoginName, profile)
		user["workEmail"], user["workMobile"] = profile.WorkEmail, profile.WorkMobile
		user["admin"], user["hasPassword"] = account.Admin, account.Password
		user["pinned"] = repo.IsAllowlistedPlatformAdmin(account.LoginName)
		user["superAdmin"] = repo.IsBusinessSuperAdmin(account.LoginName)
		out = append(out, user)
	}
	c.JSON(200, out)
}

func (h *businessWorkflowHandlers) createPlatformUser(c *gin.Context) {
	if !h.requirePlatform(c) || !workInteractive(c) {
		return
	}
	var req struct{ Login, Password, ConfirmPassword string }
	if !workBind(c, &req) {
		return
	}
	if req.Password != req.ConfirmPassword {
		workAbort(c, 400, "两次输入的密码不一致")
		return
	}
	req.Login = strings.TrimSpace(req.Login)
	if !loginPattern.MatchString(req.Login) || len(req.Password) < 10 || len(req.Password) > repo.MaxPasswordLength ||
		repo.IsAllowlistedPlatformAdmin(req.Login) {
		workAbort(c, 400, "请检查账号名称与初始密码")
		return
	}
	registerMu.Lock()
	user, err := h.repo.CreateBusinessAccount(req.Login, req.Password, workActor(c).ID)
	registerMu.Unlock()
	if errors.Is(err, repo.ErrLoginTaken) {
		workAbort(c, 409, "该账号已存在")
		return
	}
	if err != nil {
		workError(c, err)
		return
	}

	c.JSON(201, profileView(user.ID, user.LoginName, domain.BusinessUserProfile{}))
}

func (h *businessWorkflowHandlers) changePlatformUser(c *gin.Context) {
	if !h.requirePlatform(c) || !workInteractive(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	user, found := h.repo.User(id)
	if !found {
		workAbort(c, 404, "找不到该账号")
		return
	}
	actor := workActor(c)
	superAdmin := repo.IsBusinessSuperAdmin(user.LoginName)
	if superAdmin && actor.ID != user.ID {
		workAbort(c, 403, "仅超级管理员本人可修改此账号")
		return
	}
	if c.Param("action") == "directory" {
		h.saveDirectoryContact(c, user)
		return
	}
	if superAdmin {
		workAbort(c, 403, "请在账户设置中修改资料和密码")
		return
	}
	if c.Param("action") == "profile" {
		if h.saveAccountProfile(c, id) {
			c.Status(204)
		}
		return
	}
	if c.Param("action") == "password" {
		if id == workActor(c).ID {
			workAbort(c, 400, "请在账号设置中修改自己的密码")
			return
		}
		h.changePassword(c, id)
		return
	}
	if id == workActor(c).ID || repo.IsAllowlistedPlatformAdmin(user.LoginName) {
		workAbort(c, 403, "此账号的角色和状态不能在这里修改")
		return
	}
	var err error
	switch c.Param("action") {
	case "status":
		var req struct{ Disabled *bool }
		if !workBind(c, &req) {
			return
		}
		if req.Disabled == nil {
			workAbort(c, 400, "请选择账号状态")
			return
		}
		err = h.repo.SetBusinessAccountStatus(id, workActor(c).ID, *req.Disabled)
	case "role":
		if !repo.IsBusinessSuperAdmin(workActor(c).LoginName) {
			workAbort(c, 403, "只有超级管理员可以调整平台管理员")
			return
		}
		var req struct{ Role string }
		if !workBind(c, &req) {
			return
		}
		if req.Role != "user" && req.Role != "admin" {
			workAbort(c, 400, "请选择平台角色")
			return
		}
		err = h.repo.SetBusinessPlatformRole(id, workActor(c).ID, req.Role)
	default:
		workAbort(c, 404, "找不到该操作")
		return
	}
	if err != nil {
		if errors.Is(err, repo.ErrBusinessWorkspaceOwned) {
			workAbort(c, 409, err.Error())
			return
		}
		workError(c, err)
		return
	}
	c.Status(204)
}

var directoryMobile = regexp.MustCompile(`^\+?[0-9]{6,20}$`)

func (h *businessWorkflowHandlers) saveDirectoryContact(c *gin.Context, user domain.User) {
	actor := workActor(c)
	if h.repo.IsPlatformAdmin(user.LoginName) && actor.ID != user.ID && !repo.IsBusinessSuperAdmin(actor.LoginName) {
		workAbort(c, 403, "仅超级管理员可调整其他管理员的工作联系方式")
		return
	}
	var input struct{ WorkEmail, WorkMobile string }
	if !workBind(c, &input) {
		return
	}
	email := strings.TrimSpace(input.WorkEmail)
	mobile := strings.TrimSpace(input.WorkMobile)
	if email != "" {
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email || len(email) > 254 {
			workAbort(c, 400, "请输入有效的工作邮箱")
			return
		}
	}
	if mobile != "" && !directoryMobile.MatchString(mobile) {
		workAbort(c, 400, "请输入有效的工作手机号")
		return
	}
	if err := h.repo.SaveBusinessDirectoryContact(user.ID, actor.ID, email, mobile); err != nil {
		workError(c, err)
		return
	}
	c.Status(204)
}
