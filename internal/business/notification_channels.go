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
	DingTalkDirect = "dingtalk_direct"
	DingTalkGroup  = "dingtalk_group"
	FeishuGroup    = "feishu_group"
	WeComGroup     = "wecom_group"
	FeishuDirect   = "feishu_direct"
	WeComDirect    = "wecom_direct"
)

// ChannelCredential is encrypted as a unit. Webhooks store the key portion
// only so provider URLs are constructed from fixed hosts.
type ChannelCredential struct {
	AppID, Secret, Target, RobotCode string
}

var channelIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_.=+/-]{1,256}$`)

func DirectChannel(kind string) bool {
	return kind == FeishuDirect || kind == WeComDirect || kind == DingTalkDirect
}

func validChannelRecipient(kind, value string) bool {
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
	case DingTalkDirect:
		return channelIdentifier.MatchString(cfg.AppID) && cfg.Secret != "" && channelIdentifier.MatchString(cfg.RobotCode)
	case FeishuDirect:
		return strings.HasPrefix(cfg.AppID, "cli_") && channelIdentifier.MatchString(cfg.AppID) && cfg.Secret != ""
	case WeComDirect:
		agent, err := strconv.Atoi(cfg.Target)
		return channelIdentifier.MatchString(cfg.AppID) && cfg.Secret != "" && err == nil && agent > 0
	default:
		return false
	}
}

type ChannelContact struct {
	Email, Mobile string
}

func (c ChannelContact) Available(kind string) bool {
	if kind == DingTalkDirect {
		return c.Mobile != ""
	}
	return c.Email != ""
}

type ChannelMessage struct {
	ID, Title, Text, URL string
	Contact              ChannelContact
	RecipientCurrent     func() bool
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

func resolveChannelRecipient(ctx context.Context, client *http.Client, kind, token string, contact ChannelContact) (string, ChannelDelivery) {
	var reply map[string]json.RawMessage
	var result ChannelDelivery
	var recipient, code string
	withToken := "?" + url.Values{"access_token": {token}}.Encode()
	switch kind {
	case FeishuDirect:
		reply, result = channelRequest(ctx, client, http.MethodPost,
			"https://open.feishu.cn/open-apis/contact/v3/users/batch_get_id?user_id_type=open_id",
			"Authorization", "Bearer "+token, map[string]any{"emails": []string{contact.Email}, "include_resigned": false})
		code = channelResponseCode(reply, "code")
		var data struct {
			Users []struct {
				ID     string `json:"user_id"`
				Email  string `json:"email"`
				Status struct {
					Resigned bool `json:"is_resigned"`
					Frozen   bool `json:"is_frozen"`
					Exited   bool `json:"is_exited"`
				} `json:"status"`
			} `json:"user_list"`
		}
		if json.Unmarshal(reply["data"], &data) == nil && len(data.Users) == 1 {
			row := data.Users[0]
			if strings.EqualFold(row.Email, contact.Email) && !row.Status.Resigned && !row.Status.Frozen && !row.Status.Exited {
				recipient = row.ID
			}
		}
	case WeComDirect:
		reply, result = channelRequest(ctx, client, http.MethodPost,
			"https://qyapi.weixin.qq.com/cgi-bin/user/get_userid_by_email"+withToken, "", "",
			map[string]any{"email": contact.Email, "email_type": 1})
		code, recipient = channelResponseCode(reply, "errcode"), channelText(reply, "userid")
	case DingTalkDirect:
		reply, result = channelRequest(ctx, client, http.MethodPost,
			"https://oapi.dingtalk.com/topapi/v2/user/getbymobile"+withToken, "", "", map[string]string{"mobile": contact.Mobile})
		code = channelResponseCode(reply, "errcode")
		var data map[string]json.RawMessage
		if json.Unmarshal(reply["result"], &data) == nil {
			recipient = channelText(data, "userid")
		}
	}
	if result.Status == "unknown" || result.Status == "pending" || code == "45009" || code == "11232" || code == "99991400" {
		return "", ChannelDelivery{Code: result.Code, Status: "pending", Reason: "暂时无法查询应用通讯录"}
	}
	if result.Status != "" || code != "0" || !validChannelRecipient(kind, recipient) {
		return "", channelFailed(result.Code, "应用通讯录未能确认收件人，请检查工作联系方式和应用权限")
	}
	return recipient, ChannelDelivery{}
}

func SendChannel(ctx context.Context, client *http.Client, kind string, cfg ChannelCredential, message ChannelMessage, now time.Time) ChannelDelivery {
	if !ValidChannel(kind, cfg) {
		return channelFailed(0, "渠道配置无效")
	}
	if DirectChannel(kind) && !message.Contact.Available(kind) {
		return channelFailed(0, "收件人缺少工作联系方式，请到平台成员设置")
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
		recipient, result := resolveChannelRecipient(ctx, client, kind, token, message.Contact)
		if result.Status != "" {
			return result
		}
		endpoint, header, token, codeField = "https://open.feishu.cn/open-apis/im/v1/messages?receive_id_type=open_id", "Authorization", "Bearer "+token, "code"
		msgType := "interactive"
		content, _ := json.Marshal(feishuCard(message))
		if message.URL == "" {
			msgType = "text"
			content, _ = json.Marshal(map[string]string{"text": message.Text})
		}
		body = map[string]any{"receive_id": recipient, "msg_type": msgType, "content": string(content), "uuid": message.ID}
	case WeComDirect:
		query := url.Values{"corpid": {cfg.AppID}, "corpsecret": {cfg.Secret}}.Encode()
		reply, result := channelRequest(ctx, client, http.MethodGet, "https://qyapi.weixin.qq.com/cgi-bin/gettoken?"+query, "", "", nil)
		token = channelText(reply, "access_token")
		if result.Status != "" || channelResponseCode(reply, "errcode") != "0" || token == "" {
			return channelAuthResult(result)
		}
		recipient, result := resolveChannelRecipient(ctx, client, kind, token, message.Contact)
		if result.Status != "" {
			return result
		}
		endpoint, codeField = "https://qyapi.weixin.qq.com/cgi-bin/message/send?"+url.Values{"access_token": {token}}.Encode(), "errcode"
		agent, _ := strconv.Atoi(cfg.Target)
		body = map[string]any{"touser": recipient, "agentid": agent, "enable_duplicate_check": 1}
		if message.URL == "" {
			body["msgtype"], body["text"] = "text", map[string]string{"content": message.Text}
		} else {
			body["msgtype"], body["textcard"] = "textcard", map[string]string{
				"title": message.Title, "description": html.EscapeString(message.Text), "url": message.URL, "btntxt": "查看详情",
			}
		}
	case DingTalkGroup, DingTalkDirect:
		reply, result := channelRequest(ctx, client, http.MethodPost, "https://api.dingtalk.com/v1.0/oauth2/accessToken", "", "", map[string]string{"appKey": cfg.AppID, "appSecret": cfg.Secret})
		token = channelText(reply, "accessToken")
		if result.Status != "" || token == "" {
			return channelAuthResult(result)
		}
		header, codeField = "x-acs-dingtalk-access-token", "code"
		content, _ := json.Marshal(map[string]string{"content": strings.TrimSpace(message.Title + "\n" + linkText)})
		body = map[string]any{"robotCode": cfg.RobotCode, "msgKey": "sampleText", "msgParam": string(content)}
		if kind == DingTalkDirect {
			recipient, result := resolveChannelRecipient(ctx, client, kind, token, message.Contact)
			if result.Status != "" {
				return result
			}
			endpoint = "https://api.dingtalk.com/v1.0/robot/oToMessages/batchSend"
			body["userIds"] = []string{recipient}
		} else {
			endpoint = "https://api.dingtalk.com/v1.0/robot/groupMessages/send"
			body["openConversationId"] = cfg.Target
		}
	}
	if message.RecipientCurrent != nil && !message.RecipientCurrent() {
		return ChannelDelivery{Status: "skipped", Reason: "审批指派、工作联系方式或渠道权限已变化"}
	}
	reply, result := channelRequest(ctx, client, http.MethodPost, endpoint, header, token, body)
	if result.Status != "" {
		return result
	}
	code := channelResponseCode(reply, codeField)
	if kind == FeishuGroup && code == "" {
		code = channelResponseCode(reply, "StatusCode")
	}
	if kind == DingTalkDirect {
		var throttled, invalid []string
		_ = json.Unmarshal(reply["flowControlledStaffIdList"], &throttled)
		_ = json.Unmarshal(reply["invalidStaffIdList"], &invalid)
		if len(throttled) > 0 {
			return ChannelDelivery{Code: result.Code, Status: "pending", Reason: "平台限流"}
		}
		if len(invalid) > 0 {
			return channelFailed(result.Code, "钉钉未接受收件人，请检查机器人可见范围")
		}
	}
	if (kind == DingTalkGroup || kind == DingTalkDirect) && code == "" && channelText(reply, "processQueryKey") != "" {
		code = "0"
	}
	if code == "" {
		return ChannelDelivery{Code: result.Code, Status: "unknown", Reason: "平台未返回发送结果"}
	}
	if code == "45009" || code == "11232" || code == "230020" {
		return ChannelDelivery{Code: result.Code, Status: "pending", Reason: "平台限流"}
	}
	if code != "0" || (channelText(reply, "invaliduser") != "" || channelText(reply, "unlicenseduser") != "") {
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
