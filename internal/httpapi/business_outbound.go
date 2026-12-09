package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"log"
	"net"
	"net/http"

	"agentflow/internal/business"
	"agentflow/internal/repo"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type businessOutboundHandlers struct {
	*deps
	workflow *businessWorkflowHandlers
}

var businessOutboundEvents = []string{"approval.waiting", "run.needs_input", "run.succeeded", "run.failed", "approval.reassigned", "approval.overdue", "monitor.opened", "monitor.recovered"}

func outboundEndpoint(value string) bool {
	endpoint, err := url.Parse(value)
	if err != nil || len(value) > 2000 || endpoint.Scheme != "https" || endpoint.User != nil ||
		endpoint.Hostname() == "" || endpoint.Fragment != "" || endpoint.RawQuery != "" || endpoint.ForceQuery {
		return false
	}
	for _, host := range strings.Split(os.Getenv("LUMAFLOW_OUTBOUND_HOSTS"), ",") {
		if strings.EqualFold(strings.TrimSpace(host), endpoint.Host) {
			return true
		}
	}
	return false
}

func outboundKey(projectID, destination, id string) string {
	endpoint, err := url.Parse(destination)
	var keys map[string]map[string]map[string]string
	if err != nil || id == "" || json.Unmarshal([]byte(os.Getenv("LUMAFLOW_OUTBOUND_KEYS")), &keys) != nil {
		return ""
	}
	key := keys[projectID][strings.ToLower(endpoint.Host)][id]
	if len(key) < 32 {
		return ""
	}
	return key
}

func (h *businessOutboundHandlers) outbound(c *gin.Context) {
	p, ok := h.workflow.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	if c.Request.Method == http.MethodGet {
		items, err := h.repo.BusinessSubscriptions(p.ID)
		if err != nil {
			workError(c, err)
			return
		}
		c.JSON(200, items)
		return
	}
	if !workInteractive(c) {
		return
	}
	if c.Request.Method == http.MethodDelete {
		id := c.Param("subscriptionId")
		if err := h.repo.DeleteBusinessSubscription(p.ID, id, h.auditEvent(c, p.ID, id, "notification.subscription.delete")); err != nil {
			workError(c, err)
			return
		}
		c.Status(204)
		return
	}
	var input struct {
		ID, Name, Endpoint, FlowID, KeyID, ChannelID string
		Events                                       []string
	}
	if !workBind(c, &input) {
		return
	}
	if c.FullPath() == workAPI+"/spaces/:id/outbound/check" {
		conflict, err := h.repo.BusinessSubscriptionDuplicate(domain.BusinessSubscription{
			ID: input.ID, ProjectID: p.ID, Name: input.Name, ChannelID: input.ChannelID,
			Endpoint: strings.TrimSpace(input.Endpoint), FlowID: input.FlowID, Events: input.Events,
		})
		if err != nil {
			workError(c, err)
			return
		}
		c.JSON(200, gin.H{"duplicate": conflict.Name || conflict.Delivery, "message": conflict.Error(), "conflicts": conflict.Messages()})
		return
	}
	input.Endpoint = strings.TrimSpace(input.Endpoint)
	if !workName(input.Name) {
		workAbort(c, 400, "请填写通知名称")
		return
	}
	var channel domain.BusinessNotificationChannel
	if input.ChannelID != "" {
		var err error
		channel, err = h.repo.BusinessNotificationChannel(input.ChannelID)
		if err != nil || channel.Disabled || !slices.Contains(channel.Spaces, p.ID) {
			workAbort(c, 400, "请选择已授权的通知渠道")
			return
		}
		input.Endpoint, input.KeyID = "", ""
	} else if !outboundEndpoint(input.Endpoint) || len(input.KeyID) > 100 || outboundKey(p.ID, input.Endpoint, input.KeyID) == "" {
		workAbort(c, 400, "请选择通知渠道或使用部署方允许的 HTTPS 地址和签名密钥编号")
		return
	}
	slices.Sort(input.Events)
	input.Events = slices.Compact(input.Events)
	if len(input.Events) == 0 || slices.ContainsFunc(input.Events, func(event string) bool { return !slices.Contains(businessOutboundEvents, event) }) {
		workAbort(c, 400, "请选择有效的通知事件")
		return
	}
	if business.DirectChannel(channel.Kind) && slices.ContainsFunc(input.Events, func(event string) bool {
		return event != "approval.waiting" && event != "approval.reassigned" && event != "approval.overdue"
	}) {
		workAbort(c, 400, "定向卡片仅支持审批通知")
		return
	}
	if input.FlowID != "" {
		flow, err := h.repo.BusinessFlow(input.FlowID)
		if err != nil || flow.ProjectID != p.ID || flow.Version == 0 {
			workAbort(c, 400, "请选择本空间已发布的流程")
			return
		}
	}
	item := domain.BusinessSubscription{ID: c.Param("subscriptionId"), ProjectID: p.ID, Name: strings.TrimSpace(input.Name),
		ChannelID: input.ChannelID, Endpoint: input.Endpoint, FlowID: input.FlowID, KeyID: input.KeyID, Events: input.Events}
	if c.Request.Method == http.MethodPut {
		if err := h.repo.UpdateBusinessSubscription(&item, h.auditEvent(c, p.ID, item.ID, "notification.subscription.update")); err != nil {
			workError(c, err)
			return
		}
		c.JSON(200, item)
		return
	}
	item.ID = uuid.NewString()
	if err := h.repo.CreateBusinessSubscriptionWithAudit(&item, h.auditEvent(c, p.ID, item.ID, "notification.subscription.create")); err != nil {
		workError(c, err)
		return
	}
	c.JSON(201, item)
}

func (h *businessOutboundHandlers) outboundDeliveries(c *gin.Context) {
	p, ok := h.workflow.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	h.deliveryPage(c, p.ID, c.Query("subscriptionId"), true)
}

func (h *businessOutboundHandlers) deliveryPage(c *gin.Context, project, subscription string, listChannels bool) {
	from, until, ok := workDateRange(c)
	if !ok {
		return
	}
	size, _, ok := workPageSize(c, 30)
	if !ok {
		return
	}
	query := repo.BusinessDeliveryQuery{
		PageSize: size, Project: project, Subscription: subscription, Channel: c.Query("channelId"), FlowName: strings.TrimSpace(c.Query("flowName")),
		Before: c.Query("before"), Event: c.Query("event"), Status: c.Query("status"), From: from, Until: until,
	}
	if len([]rune(query.FlowName)) > 160 {
		workAbort(c, 400, "流程名称不能超过 160 个字符")
		return
	}
	items, err := h.repo.BusinessDeliveryPage(query)
	if err != nil {
		workError(c, err)
		return
	}
	var next string
	if len(items) > size {
		items = items[:size]
		next = items[size-1].ID
	}
	out := gin.H{"items": items, "next": next, "pageSize": size}
	if listChannels && query.Before == "" {
		channels, err := h.repo.BusinessDeliveryChannels(project)
		if err != nil {
			workError(c, err)
			return
		}
		out["channels"] = channels
	}
	c.JSON(200, out)
}

func (h *businessOutboundHandlers) outboundAction(c *gin.Context) {
	p, ok := h.workflow.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	sub, err := h.repo.BusinessSubscription(p.ID, c.Param("subscriptionId"))
	if err != nil {
		workError(c, err)
		return
	}
	now := time.Now().UTC()
	if c.Request.Method != http.MethodGet && !workInteractive(c) {
		return
	}
	switch c.Param("action") {
	case "deliveries":
		if c.Request.Method != http.MethodGet {
			c.Status(http.StatusMethodNotAllowed)
			return
		}
		if c.Query("paged") == "true" {
			h.deliveryPage(c, p.ID, sub.ID, false)
			return
		}
		items, err := h.repo.BusinessDeliveries(p.ID, sub.ID)
		if err != nil {
			workError(c, err)
			return
		}
		c.JSON(200, items)
		return
	case "pause", "resume", "test", "retry":
		if c.Request.Method != http.MethodPost {
			c.Status(http.StatusMethodNotAllowed)
			return
		}
	default:
		c.Status(http.StatusNotFound)
		return
	}
	switch c.Param("action") {
	case "pause", "resume":
		err = h.repo.SetBusinessSubscriptionStatusWithAudit(p.ID, sub.ID, c.Param("action") == "pause", h.auditEvent(c, p.ID, sub.ID, "notification.subscription."+c.Param("action")))
	default:
		if sub.Disabled {
			workAbort(c, 409, "请先启用通知")
			return
		}
		if c.Param("action") == "test" {
			var req struct{ UserID int64 }
			if sub.ChannelID != "" {
				channel, lookup := h.repo.BusinessNotificationChannel(sub.ChannelID)
				if lookup != nil || channel.Disabled || !slices.Contains(channel.Spaces, p.ID) {
					workAbort(c, 409, "通知渠道不可用")
					return
				}
				if business.DirectChannel(channel.Kind) {
					if !workBind(c, &req) {
						return
					}
					if !p.HasWritableMember(req.UserID) || !h.repo.BusinessAccountEnabled(req.UserID) {
						workAbort(c, 400, "请选择可用的空间成员试发")
						return
					}
				}
			}
			err = h.repo.CreateBusinessTestDelivery(domain.BusinessDelivery{ID: uuid.NewString(), SubscriptionID: sub.ID,
				ProjectID: p.ID, FlowID: sub.FlowID, ChannelID: &sub.ChannelID, RouteVersion: sub.RouteVersion, RecipientID: req.UserID, Event: "subscription.test", Status: "pending", DueAt: now, CreatedAt: now})
		} else {
			if sub.ChannelID != "" {
				channel, err := h.repo.BusinessNotificationChannel(sub.ChannelID)
				if err != nil || channel.Disabled || !slices.Contains(channel.Spaces, p.ID) {
					workAbort(c, 409, "通知渠道不可用")
					return
				}
			}
			var input struct{ ID string }
			if !workBind(c, &input) {
				return
			}
			err = h.repo.RetryBusinessDelivery(p.ID, sub.ID, input.ID, now)
		}
	}
	if err != nil {
		workError(c, err)
		return
	}
	c.Status(http.StatusAccepted)
}

type outboundPayload struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	OccurredAt time.Time `json:"occurredAt"`
	FlowID     string    `json:"flowId,omitempty"`
	RunID      string    `json:"runId,omitempty"`
	NodeID     string    `json:"nodeId,omitempty"`
	RunAttempt int       `json:"runAttempt,omitempty"`
	URL        string    `json:"url,omitempty"`
}

var _, sharedOutboundRange, _ = net.ParseCIDR("100.64.0.0/10")

func dialOutbound(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if !ip.IP.IsGlobalUnicast() || ip.IP.IsPrivate() || sharedOutboundRange.Contains(ip.IP) {
			continue
		}
		conn, dialErr := (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if dialErr == nil {
			return conn, nil
		}
	}
	return nil, fmt.Errorf("public HTTPS destination unavailable")
}

var outboundClient = &http.Client{
	Transport:     &http.Transport{DialContext: dialOutbound, TLSHandshakeTimeout: 5 * time.Second, ForceAttemptHTTP2: true, IdleConnTimeout: 60 * time.Second},
	Timeout:       8 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func sendBusinessDelivery(ctx context.Context, client *http.Client, item domain.BusinessDelivery, url, key, detailsURL string, now time.Time) (int, string) {
	payload, err := json.Marshal(outboundPayload{ID: item.ID, Type: item.Event, OccurredAt: item.CreatedAt,
		FlowID: item.FlowID, RunID: item.RunID, NodeID: item.NodeID, RunAttempt: item.Attempt, URL: detailsURL})
	if err != nil {
		return 0, "事件格式无效"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return 0, "接收地址无效"
	}
	timestamp := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write(append([]byte(timestamp+"."), payload...))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-LumaFlow-Event", item.ID)
	req.Header.Set("X-LumaFlow-Timestamp", timestamp)
	req.Header.Set("X-LumaFlow-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	response, err := client.Do(req)
	if err != nil {
		return 0, "无法连接接收方或请求超时"
	}
	response.Body.Close()
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response.StatusCode, ""
	}
	return response.StatusCode, "接收方未确认"
}

func (h *businessOutboundHandlers) outboundRunURL(item domain.BusinessDelivery) string {
	if item.RunID == "" && item.AlertID == "" {
		return ""
	}
	base := strings.TrimSpace(h.repo.PlatformSettings().PublicURL)
	if base == "" {
		base = strings.TrimSpace(os.Getenv("AGENTFLOW_PUBLIC_URL"))
	}
	address, err := domain.NormalizePublicURL(base)
	if err != nil || address == "" {
		return ""
	}
	if item.AlertID != "" && (item.Event == "monitor.opened" || item.Event == "monitor.recovered") {
		return strings.TrimRight(address, "/") + "/work/#space-monitor?" + url.Values{"alert": {item.AlertID}, "space": {item.ProjectID}}.Encode()
	}
	return strings.TrimRight(address, "/") + "/work/?" + url.Values{"task": {item.RunID}, "space": {item.ProjectID}}.Encode()
}

func (h *businessOutboundHandlers) recoverBusinessDeliveries(ctx context.Context, gate <-chan struct{}) {
	if gate != nil {
		select {
		case <-ctx.Done():
			return
		case <-gate:
		}
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.deliverBusinessNotifications(ctx, outboundClient)
		}
	}
}

func (h *businessOutboundHandlers) deliverBusinessNotifications(ctx context.Context, client *http.Client) {
	items, err := h.repo.DueBusinessDeliveries(time.Now().UTC())
	if err != nil {
		log.Printf("Luma Flow: could not load pending outbound notifications")
		return
	}
	for _, item := range items {
		now := time.Now().UTC()
		if ok, err := h.repo.ClaimBusinessDelivery(item, now); err != nil || !ok {
			continue
		}
		code, message := 0, "接收地址或签名密钥配置无效"
		status, due := "failed", now
		sub, err := h.repo.BusinessSubscription(item.ProjectID, item.SubscriptionID)
		space, active := h.repo.Project(item.ProjectID)
		key := outboundKey(sub.ProjectID, sub.Endpoint, sub.KeyID)
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			status, message = "skipped", "通知设置已删除"
		case err == nil && item.RouteVersion != sub.RouteVersion:
			status, message = "skipped", "通知渠道已变更"
		case err == nil && (sub.Disabled || !active || space.BusinessFrozen || space.ArchivedAt != nil):
			status, message = "pending", "订阅或空间已暂停"
		case err == nil && sub.ChannelID != "" && item.Status == "sending":
			status, message = "unknown", "上次发送中断，请核对接收记录"
		case item.Tries >= 5:
			message = "投递未确认，请检查接收记录后重投"
		case err == nil && sub.ChannelID != "":
			result := h.deliverChannel(ctx, client, sub, item, space, now)
			code, status, message = result.Code, result.Status, result.Reason
			if status == "pending" {
				if item.Tries >= 4 {
					status = "failed"
				} else {
					due = now.Add(time.Duration(1<<item.Tries) * 15 * time.Second)
				}
			}
		case err == nil && outboundEndpoint(sub.Endpoint) && key != "":
			code, message = sendBusinessDelivery(ctx, client, item, sub.Endpoint, key, h.outboundRunURL(item), now)
			if message == "" {
				status = "sent"
			} else if item.Tries < 4 && (code == 0 || code == 429 || code >= 500) {
				status, due = "pending", now.Add(time.Duration(1<<item.Tries)*15*time.Second)
			}
		}
		if err := h.repo.FinishBusinessDelivery(item, status, code, message, due); err != nil {
			log.Printf("Luma Flow: could not record outbound notification delivery")
		}
	}
}

func (h *businessOutboundHandlers) auditEvent(c *gin.Context, project, id, action string) domain.BusinessAuditEvent {
	return domain.BusinessAuditEvent{ActorID: workActor(c).ID, ProjectID: project, Target: id, Action: action}
}

func (h *businessOutboundHandlers) channels(c *gin.Context) {
	spaceID := c.Param("id")
	if spaceID != "" {
		if _, ok := h.workflow.managedSpace(c, spaceID); !ok {
			return
		}
	} else if !h.isPlatformAdmin(c.Request) {
		workAbort(c, 403, "需要平台管理员权限")
		return
	}
	if c.Request.Method == http.MethodGet {
		items, err := h.repo.BusinessNotificationChannels()
		if err != nil {
			workError(c, err)
			return
		}
		if spaceID != "" {
			items = slices.DeleteFunc(items, func(item domain.BusinessNotificationChannel) bool {
				return item.Disabled || !slices.Contains(item.Spaces, spaceID)
			})
			for i := range items {
				items[i].Spaces = nil
			}
		}
		c.JSON(200, items)
		return
	}
	if !workInteractive(c) {
		return
	}
	var req struct {
		ID, Kind, Name string
		Spaces         []string
		Disabled       *bool
		Credential     *business.ChannelCredential
	}
	if !workBind(c, &req) {
		return
	}
	if c.FullPath() == workAPI+"/platform/notification-channels/check" {
		duplicate, err := h.repo.BusinessChannelDuplicate(req.ID, req.Name)
		if err != nil {
			workError(c, err)
			return
		}
		workDuplicateCheck(c, duplicate, repo.ErrBusinessChannelDuplicate)
		return
	}
	if req.Disabled != nil {
		workAbort(c, 400, "请在渠道列表启用或停用渠道")
		return
	}

	if req.Credential != nil {
		normalized := business.NormalizeChannelCredential(req.Kind, *req.Credential)
		req.Credential = &normalized
	}
	if !workName(req.Name) || len(req.Spaces) > 500 || (req.Credential != nil && !business.ValidChannel(req.Kind, *req.Credential)) {
		workAbort(c, 400, "请检查渠道名称、类型和配置")
		return
	}
	newChannel := req.ID == ""
	if newChannel {
		if req.Credential == nil {
			workAbort(c, 400, "请填写渠道凭据")
			return
		}
		req.ID = uuid.NewString()
	} else {
		item, err := h.repo.BusinessNotificationChannel(req.ID)
		if err != nil {
			workError(c, err)
			return
		}
		if item.Kind != req.Kind {
			workAbort(c, 409, "渠道类型已固定")
			return
		}
	}
	slices.Sort(req.Spaces)
	req.Spaces = slices.Compact(req.Spaces)
	for _, id := range req.Spaces {
		if p, ok := h.repo.Project(id); !ok || p.ArchivedAt != nil {
			workAbort(c, 400, "请选择仍在使用的空间")
			return
		}
	}
	channel := domain.BusinessNotificationChannel{ID: req.ID, Name: strings.TrimSpace(req.Name), Kind: req.Kind, Spaces: req.Spaces}
	if err := h.repo.SaveBusinessNotificationChannel(&channel, req.Credential, newChannel, h.auditEvent(c, "", channel.ID, "notification.channel.save")); err != nil {
		if errors.Is(err, repo.ErrCredentialKeyMissing) {
			workAbort(c, 503, "请先配置平台凭据加密密钥")
			return
		}
		workError(c, err)
		return
	}
	c.JSON(200, channel)
}

func (h *businessOutboundHandlers) channelStatus(c *gin.Context) {
	if !h.workflow.requirePlatform(c) || !workInteractive(c) {
		return
	}
	if c.Request.Method == http.MethodDelete {
		id := c.Param("channelId")
		if err := h.repo.DeleteBusinessNotificationChannel(id, h.auditEvent(c, "", id, "notification.channel.delete")); err != nil {
			workError(c, err)
			return
		}
		c.Status(204)
		return
	}
	var req struct{ Disabled *bool }
	if !workBind(c, &req) {
		return
	}
	if req.Disabled == nil {
		workAbort(c, 400, "请选择渠道状态")
		return
	}
	id := c.Param("channelId")
	action := "notification.channel.enable"
	if *req.Disabled {
		action = "notification.channel.disable"
	}
	if err := h.repo.SetBusinessNotificationChannelStatus(id, *req.Disabled, h.auditEvent(c, "", id, action)); err != nil {
		workError(c, err)
		return
	}
	c.Status(204)
}

func (h *businessOutboundHandlers) deliverChannel(ctx context.Context, client *http.Client, sub domain.BusinessSubscription, item domain.BusinessDelivery, space domain.Project, now time.Time) business.ChannelDelivery {
	channel, err := h.repo.BusinessNotificationChannel(sub.ChannelID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return business.ChannelDelivery{Status: "skipped", Reason: "通知渠道已删除"}
	}
	if err != nil || channel.Disabled || !slices.Contains(channel.Spaces, space.ID) {
		return business.ChannelDelivery{Status: "failed", Reason: "渠道已停用或空间授权已撤回"}
	}
	cfg, err := h.repo.BusinessChannelCredential(channel)
	if err != nil {
		return business.ChannelDelivery{Status: "failed", Reason: "无法读取渠道凭据"}
	}
	titles := map[string]string{
		"approval.waiting": "有待办需要审批", "approval.reassigned": "有待办转派给审批人", "approval.overdue": "审批等待超时",
		"run.needs_input": "任务退回补件", "run.succeeded": "任务已完成", "run.failed": "任务执行失败",
		"subscription.test": "Luma Flow 通知试发", "monitor.opened": "运行告警", "monitor.recovered": "运行告警已恢复",
	}
	message := business.ChannelMessage{ID: item.ID[:min(len(item.ID), 36)], Title: titles[item.Event], Text: space.Name, URL: h.outboundRunURL(item)}
	if item.FlowID != "" {
		if flow, err := h.repo.BusinessFlow(item.FlowID); err == nil && flow.ProjectID == space.ID {
			message.Text += " · " + flow.Name
		}
	}
	if item.RunID != "" {
		message.Text += "\n任务 " + item.RunID
	}
	routeCurrent := func() bool {
		live, err := h.repo.BusinessNotificationChannel(channel.ID)
		if err != nil || live.Disabled || live.Credential != channel.Credential || !slices.Contains(live.Spaces, space.ID) {
			return false
		}
		current, subErr := h.repo.BusinessSubscription(space.ID, sub.ID)
		return subErr == nil && !current.Disabled && current.RouteVersion == sub.RouteVersion
	}
	message.RecipientCurrent = routeCurrent
	if business.DirectChannel(channel.Kind) {
		userID := item.RecipientID
		if item.RunID != "" {
			userID = h.currentNotificationApprover(item)
			if userID == 0 {
				return business.ChannelDelivery{Status: "skipped", Reason: "审批已处理或指派已变化"}
			}
		} else {
			base := h.repo.PlatformSettings().PublicURL
			if base == "" {
				base = os.Getenv("AGENTFLOW_PUBLIC_URL")
			}
			if base, err := domain.NormalizePublicURL(base); err == nil && base != "" {
				message.URL = strings.TrimRight(base, "/") + "/work/"
			}
		}
		if !space.HasWritableMember(userID) || !h.repo.BusinessAccountEnabled(userID) {
			return business.ChannelDelivery{Status: "failed", Reason: "审批人已停用或没有空间权限"}
		}
		contact, ok := h.notificationContact(userID)
		if !ok || !contact.Available(channel.Kind) {
			return business.ChannelDelivery{Status: "failed", Reason: "收件人缺少工作联系方式，请到平台成员设置"}
		}
		if message.URL == "" {
			return business.ChannelDelivery{Status: "failed", Reason: "请配置可访问的应用地址"}
		}
		message.Contact = contact
		message.RecipientCurrent = func() bool {
			if item.RunID != "" && h.currentNotificationApprover(item) != userID {
				return false
			}
			p, found := h.repo.Project(space.ID)
			if !found || p.BusinessFrozen || p.ArchivedAt != nil || !p.HasWritableMember(userID) {
				return false
			}
			liveContact, ok := h.notificationContact(userID)
			return ok && liveContact == contact && routeCurrent()
		}
	}
	return business.SendChannel(ctx, client, channel.Kind, cfg, message, now)
}

func (h *businessOutboundHandlers) currentNotificationApprover(item domain.BusinessDelivery) int64 {
	run, err := h.repo.BusinessRun(item.RunID)
	if err != nil || run.ProjectID != item.ProjectID || run.Attempt != item.Attempt {
		return 0
	}
	release, err := h.repo.BusinessRelease(run.ReleaseID)
	if err != nil || release.Number == 0 || release.FlowID != item.FlowID {
		return 0
	}
	execution, found := h.repo.BusinessRunProgress(run.EngineID())
	node := execution.Nodes[item.NodeID]
	if !found || execution.CancelRequested || domain.TerminalRunStatus(execution.Status) || node == nil || node.Status != "waiting_approval" {
		return 0
	}
	decisionID := fmt.Sprintf("%s:%d:%s:%d", run.ID, run.Attempt, item.NodeID, node.Attempt)
	if _, err := h.repo.BusinessDecision(decisionID); !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0
	}
	for _, entry := range release.ExecutionDefinition().Nodes {
		if entry.ID == item.NodeID && entry.Type == "approval" {
			assigned := approvalAssignee(run, entry)
			if assigned != run.OwnerID {
				return assigned
			}
		}
	}
	return 0
}

func (h *businessOutboundHandlers) notificationContact(userID int64) (business.ChannelContact, bool) {
	profile, err := h.repo.BusinessProfile(userID)
	return business.ChannelContact{Email: profile.WorkEmail, Mobile: profile.WorkMobile}, err == nil && userID > 0 && !profile.Disabled
}

func (h *businessOutboundHandlers) testChannel(c *gin.Context) {
	if !h.workflow.requirePlatform(c) || !workInteractive(c) {
		return
	}
	var req struct{ Text string }
	if !workBind(c, &req) {
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" || len([]rune(req.Text)) > 500 {
		workAbort(c, 400, "请输入 1 至 500 字的试发消息")
		return
	}
	channel, err := h.repo.BusinessNotificationChannel(c.Param("channelId"))
	if err != nil {
		workError(c, err)
		return
	}
	if channel.Disabled {
		workAbort(c, 409, "请先启用渠道")
		return
	}
	if !business.DirectChannel(channel.Kind) && channel.Kind != business.DingTalkGroup {
		workAbort(c, 400, "该渠道只支持群通知，请使用私聊渠道向自己试发")
		return
	}
	actor := workActor(c).ID
	result := h.sendChannelTest(c.Request.Context(), outboundClient, channel, actor, req.Text)
	event := h.auditEvent(c, "", channel.ID, "notification.channel.test")
	event.Detail = result.Status
	if err := h.repo.RecordBusinessAudit(event); err != nil {
		log.Printf("Luma Flow: could not record channel test audit")
	}
	c.JSON(200, gin.H{"status": result.Status, "code": result.Code, "reason": result.Reason})
}

func (h *businessOutboundHandlers) sendChannelTest(ctx context.Context, client *http.Client, channel domain.BusinessNotificationChannel, actor int64, text string) business.ChannelDelivery {
	cfg, err := h.repo.BusinessChannelCredential(channel)
	if err != nil {
		return business.ChannelDelivery{Status: "failed", Reason: "无法读取渠道凭据"}
	}
	kind := channel.Kind
	if kind == business.DingTalkGroup {
		kind = business.DingTalkDirect
	}
	contact, ok := h.notificationContact(actor)
	if !ok || !contact.Available(kind) {
		return business.ChannelDelivery{Status: "failed", Reason: "请先在平台成员设置自己的工作联系方式"}
	}
	message := business.ChannelMessage{ID: uuid.NewString(), Text: text, Contact: contact, RecipientCurrent: func() bool {
		live, err := h.repo.BusinessNotificationChannel(channel.ID)
		current, active := h.notificationContact(actor)
		return active && current == contact && err == nil && !live.Disabled && live.Credential == channel.Credential
	}}
	result := business.SendChannel(ctx, client, kind, cfg, message, time.Now().UTC())
	if result.Status == "pending" {
		result.Status = "failed"
	}
	return result
}
