package business

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DingTalkGroup = "dingtalk_group"
	FeishuGroup   = "feishu_group"
	WeComGroup    = "wecom_group"
	FeishuDirect  = "feishu_direct"
	WeComDirect   = "wecom_direct"
)

// ChannelCredential is encrypted as a unit. Webhooks store the key portion
// only so provider URLs are constructed from fixed hosts.
type ChannelCredential struct {
	AppID, Secret, Target, RobotCode string
}

var channelIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_.=+/-]{1,256}$`)

func DirectChannel(kind string) bool { return kind == FeishuDirect || kind == WeComDirect }

func ValidChannelRecipient(kind, value string) bool {
	return channelIdentifier.MatchString(value) && (kind != FeishuDirect || strings.HasPrefix(value, "ou_"))
}

// NormalizeChannelCredential accepts the original group webhook URL or its
// key. Delivery still uses the provider's fixed endpoint.
func NormalizeChannelCredential(kind string, cfg ChannelCredential) ChannelCredential {
	cfg.Target = strings.TrimSpace(cfg.Target)
	if !strings.Contains(cfg.Target, "://") {
		return cfg
	}
	raw := cfg.Target
	cfg.Target = ""
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return cfg
	}
	switch kind {
	case FeishuGroup:
		if u.Host == "open.feishu.cn" && u.RawQuery == "" {
			cfg.Target, _ = strings.CutPrefix(u.Path, "/open-apis/bot/v2/hook/")
			if strings.Contains(cfg.Target, "/") {
				cfg.Target = ""
			}
		}
	case WeComGroup:
		if u.Host == "qyapi.weixin.qq.com" && u.Path == "/cgi-bin/webhook/send" {
			cfg.Target = u.Query().Get("key")
		}
	}
	return cfg
}

func ValidChannel(kind string, cfg ChannelCredential) bool {
	if len(cfg.Secret) > 512 || strings.ContainsAny(cfg.Secret, "\r\n") {
		return false
	}
	switch kind {
	case FeishuGroup:
		return channelIdentifier.MatchString(cfg.Target)
	case WeComGroup:
		return channelIdentifier.MatchString(cfg.Target)
	case DingTalkGroup:
		return channelIdentifier.MatchString(cfg.AppID) && cfg.Secret != "" &&
			channelIdentifier.MatchString(cfg.RobotCode) && channelIdentifier.MatchString(cfg.Target)
	case FeishuDirect:
		return strings.HasPrefix(cfg.AppID, "cli_") && channelIdentifier.MatchString(cfg.AppID) && cfg.Secret != ""
	case WeComDirect:
		agent, err := strconv.Atoi(cfg.Target)
		return channelIdentifier.MatchString(cfg.AppID) && cfg.Secret != "" && err == nil && agent > 0
	default:
		return false
	}
}

type ChannelMessage struct {
	ID, Title, Text, URL, Recipient string
	RecipientCurrent                func() bool
}

type ChannelDelivery struct {
	Code           int
	Status, Reason string
}

func channelFailed(code int, reason string) ChannelDelivery {
	return ChannelDelivery{Code: code, Status: "failed", Reason: reason}
}

func channelRequest(ctx context.Context, client *http.Client, method, endpoint, header, token string, payload any) (map[string]json.RawMessage, ChannelDelivery) {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, channelFailed(0, "消息格式无效")
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, channelFailed(0, "平台请求配置无效")
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if header != "" {
		req.Header.Set(header, token)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, ChannelDelivery{Status: "unknown", Reason: "连接中断或超时，请核对接收记录"}
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return nil, ChannelDelivery{Code: res.StatusCode, Status: "pending", Reason: "平台限流或暂时不可用"}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, channelFailed(res.StatusCode, "平台拒绝请求，请检查应用权限和目标")
	}
	var result map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&result); err != nil {
		return nil, ChannelDelivery{Code: res.StatusCode, Status: "unknown", Reason: "平台返回无法识别，请核对接收记录"}
	}
	return result, ChannelDelivery{Code: res.StatusCode}
}

func channelResponseCode(reply map[string]json.RawMessage, field string) string {
	raw, ok := reply[field]
	if !ok {
		return ""
	}
	var code string
	if json.Unmarshal(raw, &code) == nil {
		return code
	}
	return string(raw)
}

func channelText(reply map[string]json.RawMessage, field string) string {
	var text string
	_ = json.Unmarshal(reply[field], &text)
	return text
}

func feishuCard(message ChannelMessage) map[string]any {
	contents := []any{map[string]any{"tag": "div", "text": map[string]string{"tag": "plain_text", "content": message.Text}}}
	if message.URL != "" {
		contents = append(contents, map[string]any{"tag": "action", "actions": []any{
			map[string]any{"tag": "button", "type": "primary", "url": message.URL, "text": map[string]string{"tag": "plain_text", "content": "查看详情"}},
		}})
	}
	return map[string]any{"header": map[string]any{"title": map[string]string{"tag": "plain_text", "content": message.Title}}, "elements": contents}
}

func SendChannel(ctx context.Context, client *http.Client, kind string, cfg ChannelCredential, message ChannelMessage, now time.Time) ChannelDelivery {
	if !ValidChannel(kind, cfg) || (DirectChannel(kind) && !ValidChannelRecipient(kind, message.Recipient)) {
		return channelFailed(0, "渠道配置或成员绑定无效")
	}
	var endpoint, header, token, codeField string
	var body map[string]any
	linkText := strings.TrimSpace(message.Text + "\n" + message.URL)
	switch kind {
	case FeishuGroup:
		endpoint = "https://open.feishu.cn/open-apis/bot/v2/hook/" + url.PathEscape(cfg.Target)
		codeField = "code"
		body = map[string]any{"msg_type": "interactive", "card": feishuCard(message)}
		if cfg.Secret != "" {
			timestamp := strconv.FormatInt(now.Unix(), 10)
			mac := hmac.New(sha256.New, []byte(timestamp+"\n"+cfg.Secret))
			body["timestamp"], body["sign"] = timestamp, base64.StdEncoding.EncodeToString(mac.Sum(nil))
		}
	case WeComGroup:
		endpoint = "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?" + url.Values{"key": {cfg.Target}}.Encode()
		codeField = "errcode"
		body = map[string]any{"msgtype": "text", "text": map[string]string{"content": message.Title + "\n" + linkText}}
	case FeishuDirect:
		reply, result := channelRequest(ctx, client, http.MethodPost, "https://open.feishu.cn/open-apis/auth/v3/tenant_access_token/internal", "", "", map[string]string{"app_id": cfg.AppID, "app_secret": cfg.Secret})
		token = channelText(reply, "tenant_access_token")
		if result.Status != "" || channelResponseCode(reply, "code") != "0" || token == "" {
			return channelAuthResult(result)
		}
		endpoint, header, token, codeField = "https://open.feishu.cn/open-apis/im/v1/messages?receive_id_type=open_id", "Authorization", "Bearer "+token, "code"
		card, _ := json.Marshal(feishuCard(message))
		body = map[string]any{"receive_id": message.Recipient, "msg_type": "interactive", "content": string(card), "uuid": message.ID}
	case WeComDirect:
		query := url.Values{"corpid": {cfg.AppID}, "corpsecret": {cfg.Secret}}.Encode()
		reply, result := channelRequest(ctx, client, http.MethodGet, "https://qyapi.weixin.qq.com/cgi-bin/gettoken?"+query, "", "", nil)
		token = channelText(reply, "access_token")
		if result.Status != "" || channelResponseCode(reply, "errcode") != "0" || token == "" {
			return channelAuthResult(result)
		}
		if message.URL == "" {
			return channelFailed(0, "请配置可访问的应用地址")
		}
		endpoint, codeField = "https://qyapi.weixin.qq.com/cgi-bin/message/send?"+url.Values{"access_token": {token}}.Encode(), "errcode"
		agent, _ := strconv.Atoi(cfg.Target)
		body = map[string]any{"touser": message.Recipient, "agentid": agent, "msgtype": "textcard", "enable_duplicate_check": 1,
			"textcard": map[string]string{"title": message.Title, "description": html.EscapeString(message.Text), "url": message.URL, "btntxt": "查看详情"}}
	case DingTalkGroup:
		reply, result := channelRequest(ctx, client, http.MethodPost, "https://api.dingtalk.com/v1.0/oauth2/accessToken", "", "", map[string]string{"appKey": cfg.AppID, "appSecret": cfg.Secret})
		token = channelText(reply, "accessToken")
		if result.Status != "" || token == "" {
			return channelAuthResult(result)
		}
		endpoint, header = "https://api.dingtalk.com/v1.0/robot/groupMessages/send", "x-acs-dingtalk-access-token"
		content, _ := json.Marshal(map[string]string{"content": message.Title + "\n" + linkText})
		body = map[string]any{"robotCode": cfg.RobotCode, "openConversationId": cfg.Target, "msgKey": "sampleText", "msgParam": string(content)}
	}
	if message.RecipientCurrent != nil && !message.RecipientCurrent() {
		return ChannelDelivery{Status: "skipped", Reason: "审批指派、成员绑定或渠道权限已变化"}
	}
	reply, result := channelRequest(ctx, client, http.MethodPost, endpoint, header, token, body)
	if result.Status != "" {
		return result
	}
	code := channelResponseCode(reply, codeField)
	if kind == FeishuGroup && code == "" {
		code = channelResponseCode(reply, "StatusCode")
	}
	if kind == DingTalkGroup && channelText(reply, "processQueryKey") != "" {
		code = "0"
	}
	if code == "" {
		return ChannelDelivery{Code: result.Code, Status: "unknown", Reason: "平台未返回发送结果"}
	}
	if code == "45009" || code == "11232" || code == "230020" {
		return ChannelDelivery{Code: result.Code, Status: "pending", Reason: "平台限流"}
	}
	if code != "0" || channelText(reply, "invaliduser") != "" {
		return channelFailed(result.Code, "平台拒绝投递，请检查权限、可见范围与目标")
	}
	return ChannelDelivery{Code: result.Code, Status: "sent"}
}

func channelAuthResult(result ChannelDelivery) ChannelDelivery {
	if result.Status == "unknown" || result.Status == "pending" {
		result.Status, result.Reason = "pending", "暂时无法获取应用访问令牌"
		return result
	}
	return channelFailed(result.Code, "无法获取应用访问令牌，请检查配置")
}
