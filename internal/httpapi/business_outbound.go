package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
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

var businessOutboundEvents = []string{"approval.waiting", "run.needs_input", "run.succeeded", "run.failed"}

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

func (h *businessWorkflowHandlers) outbound(c *gin.Context) {
	p, ok := h.managedSpace(c, c.Param("id"))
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
	var input struct {
		Name, Endpoint, FlowID, KeyID string
		Events                        []string
	}
	if !workBind(c, &input) {
		return
	}
	input.Endpoint = strings.TrimSpace(input.Endpoint)
	if !workName(input.Name) || !outboundEndpoint(input.Endpoint) || len(input.KeyID) > 100 || outboundKey(p.ID, input.Endpoint, input.KeyID) == "" {
		workAbort(c, 400, "请填写名称，并使用部署方允许的 HTTPS 地址和签名密钥编号")
		return
	}
	slices.Sort(input.Events)
	input.Events = slices.Compact(input.Events)
	if len(input.Events) == 0 || slices.ContainsFunc(input.Events, func(event string) bool { return !slices.Contains(businessOutboundEvents, event) }) {
		workAbort(c, 400, "请选择有效的通知事件")
		return
	}
	if input.FlowID != "" {
		flow, err := h.repo.BusinessFlow(input.FlowID)
		if err != nil || flow.ProjectID != p.ID || flow.Version == 0 {
			workAbort(c, 400, "请选择本空间已发布的流程")
			return
		}
	}
	item := domain.BusinessSubscription{ID: uuid.NewString(), ProjectID: p.ID, Name: strings.TrimSpace(input.Name),
		Endpoint: input.Endpoint, FlowID: input.FlowID, KeyID: input.KeyID, Events: input.Events}
	if err := h.repo.CreateBusinessSubscription(&item); err != nil {
		workError(c, err)
		return
	}
	c.JSON(201, item)
}

func (h *businessWorkflowHandlers) outboundAction(c *gin.Context) {
	p, ok := h.managedSpace(c, c.Param("id"))
	if !ok {
		return
	}
	sub, err := h.repo.BusinessSubscription(p.ID, c.Param("subscriptionId"))
	if err != nil {
		workError(c, err)
		return
	}
	now := time.Now().UTC()
	switch c.Param("action") {
	case "deliveries":
		if c.Request.Method != http.MethodGet {
			c.Status(http.StatusMethodNotAllowed)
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
		err = h.repo.SetBusinessSubscriptionStatus(p.ID, sub.ID, c.Param("action") == "pause")
	default:
		if sub.Disabled {
			workAbort(c, 409, "请先启用通知")
			return
		}
		if c.Param("action") == "test" {
			err = h.repo.CreateBusinessTestDelivery(domain.BusinessDelivery{ID: uuid.NewString(), SubscriptionID: sub.ID,
				ProjectID: p.ID, Event: "subscription.test", Status: "pending", DueAt: now, CreatedAt: now})
		} else {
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

var outboundClient = &http.Client{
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

func (h *businessWorkflowHandlers) outboundRunURL(item domain.BusinessDelivery) string {
	if item.RunID == "" {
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
	return strings.TrimRight(address, "/") + "/work/?" + url.Values{"task": {item.RunID}, "space": {item.ProjectID}}.Encode()
}

func (h *businessWorkflowHandlers) recoverBusinessDeliveries(ctx context.Context, gate <-chan struct{}) {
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

func (h *businessWorkflowHandlers) deliverBusinessNotifications(ctx context.Context, client *http.Client) {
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
		case err == nil && (sub.Disabled || !active || space.BusinessFrozen || space.ArchivedAt != nil):
			status, message = "pending", "订阅或空间已暂停"
		case item.Tries >= 5:
			message = "投递未确认，请检查接收记录后重投"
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
