package business

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type notificationTransport func(*http.Request) (*http.Response, error)

func (f notificationTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestNativeNotificationChannelRequests(t *testing.T) {
	message := ChannelMessage{ID: "test-event", Recipient: "ou_fixture", Title: "待我审批", Text: "测试空间", URL: "https://work.example.test/work/?task=example"}
	tests := []struct {
		kind                     string
		cfg                      ChannelCredential
		path, expected, response string
	}{
		{FeishuGroup, ChannelCredential{Target: "fixture", Secret: "fixture-signing-secret"}, "/open-apis/bot/v2/hook/fixture", `"sign":`, `{"code":0}`},
		{WeComGroup, ChannelCredential{Target: "fixture"}, "/cgi-bin/webhook/send", `"msgtype":"text"`, `{"errcode":0}`},
		{DingTalkGroup, ChannelCredential{AppID: "fixture", Secret: "fixture", RobotCode: "robot", Target: "group"}, "/v1.0/robot/groupMessages/send", `"openConversationId":"group"`, `{"processQueryKey":"receipt"}`},
		{FeishuDirect, ChannelCredential{AppID: "cli_fixture", Secret: "fixture"}, "/open-apis/im/v1/messages", `"receive_id":"ou_fixture"`, `{"code":0}`},
		{WeComDirect, ChannelCredential{AppID: "corp_fixture", Secret: "fixture", Target: "1000002"}, "/cgi-bin/message/send", `"touser":"ou_fixture"`, `{"errcode":0}`},
	}
	for _, test := range tests {
		t.Run(test.kind, func(t *testing.T) {
			called := false
			client := &http.Client{Transport: notificationTransport(func(req *http.Request) (*http.Response, error) {
				reply := test.response
				switch req.URL.Path {
				case "/open-apis/auth/v3/tenant_access_token/internal":
					reply = `{"code":0,"tenant_access_token":"fixture"}`
				case "/cgi-bin/gettoken":
					reply = `{"errcode":0,"access_token":"fixture"}`
				case "/v1.0/oauth2/accessToken":
					reply = `{"accessToken":"fixture"}`
				case test.path:
					called = true
					body, _ := io.ReadAll(req.Body)
					if !json.Valid(body) || !strings.Contains(string(body), test.expected) {
						t.Errorf("wrong message shape: %s", body)
					}
				default:
					return nil, fmt.Errorf("unexpected provider path: %s", req.URL.Path)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply)), Header: make(http.Header)}, nil
			})}
			if result := SendChannel(context.Background(), client, test.kind, test.cfg, message, time.Now()); !called || result.Status != "sent" {
				t.Fatalf("provider result = %#v, saw send=%v", result, called)
			}
		})
	}
}

func TestNativeNotificationUncertainAndRejectedResponses(t *testing.T) {
	for _, tc := range []struct{ response, status string }{
		{`{"errcode":40070}`, "failed"}, {`{"errcode":45009}`, "pending"}, {`{"errcode":0,"invaliduser":"staff"}`, "failed"}, {`{}`, "unknown"},
	} {
		client := &http.Client{Transport: notificationTransport(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.response))}, nil
		})}
		result := SendChannel(context.Background(), client, WeComGroup, ChannelCredential{Target: "fixture"}, ChannelMessage{}, time.Now())
		if result.Status != tc.status {
			t.Fatalf("%s produced %s", tc.response, result.Status)
		}
	}
}
