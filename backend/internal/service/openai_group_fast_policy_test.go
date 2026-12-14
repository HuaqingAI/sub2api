package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func restrictedOpenAIGroupContext(policy string) context.Context {
	return context.WithValue(context.Background(), ctxkey.Group, &Group{
		ID: 7, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true,
		OpenAIFastPolicy: policy, ForceOpenAIFast: true, ForceOpenAIUltrafast: true,
	})
}

func TestGroupOpenAIFastPolicyHTTPAndWebSocket(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	for _, policy := range []string{GroupOpenAIFastPolicyAllow, GroupOpenAIFastPolicyDowngrade, GroupOpenAIFastPolicyDeny} {
		for _, raw := range []string{"", "auto", "default", "flex", "scale", "fast", "  FAST  ", "priority", "ultrafast"} {
			for _, transport := range []string{"http", "websocket"} {
				t.Run(policy+"/"+raw+"/"+transport, func(t *testing.T) {
					svc := newOpenAIGatewayServiceWithSettings(t, DefaultOpenAIFastPolicySettings())
					body := []byte(`{"type":"response.create","model":"gpt-6.1-sol","input":"hello","previous_response_id":"resp_previous"}`)
					if raw != "" {
						var err error
						body, err = sjson.SetBytes(body, "service_tier", raw)
						require.NoError(t, err)
					}
					ctx := restrictedOpenAIGroupContext(policy)
					var updated []byte
					var err error
					if transport == "http" {
						updated, err = svc.applyOpenAIFastPolicyToBody(ctx, account, "gpt-6.1-sol", body)
					} else {
						var blocked *OpenAIFastBlockedError
						updated, blocked, err = svc.applyOpenAIFastPolicyToWSResponseCreate(ctx, account, "gpt-6.1-sol", body)
						require.NoError(t, err)
						if blocked != nil {
							err = blocked
						}
					}
					normalized := normalizedOpenAIServiceTierValue(raw)
					fast := normalized == OpenAIFastTierPriority || normalized == OpenAIFastTierUltrafast
					if policy == GroupOpenAIFastPolicyDeny && fast {
						var blocked *OpenAIFastBlockedError
						require.ErrorAs(t, err, &blocked)
						require.Contains(t, blocked.Message, "this group does not allow")
						require.Equal(t, string(body), string(updated))
						return
					}
					require.NoError(t, err)
					want := normalized
					if policy == GroupOpenAIFastPolicyAllow {
						want = OpenAIFastTierUltrafast // Existing force flags still work.
					} else if fast || raw == "" || raw == "auto" {
						want = "default"
					}
					require.Equal(t, want, gjson.GetBytes(updated, "service_tier").String())
					require.Equal(t, "hello", gjson.GetBytes(updated, "input").String())
					require.Equal(t, "resp_previous", gjson.GetBytes(updated, "previous_response_id").String())
				})
			}
		}
	}
}

func TestGroupOpenAIFastPolicyOverridesGlobalAcceleration(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	for _, policy := range []string{GroupOpenAIFastPolicyDowngrade, GroupOpenAIFastPolicyDeny} {
		for _, action := range []string{OpenAIFastPolicyActionForcePriority, BetaPolicyActionFilter, BetaPolicyActionPass} {
			t.Run(policy+"/"+action, func(t *testing.T) {
				settings := &OpenAIFastPolicySettings{Rules: []OpenAIFastPolicyRule{
					{ServiceTier: OpenAIFastTierMissing, Action: OpenAIFastPolicyActionForcePriority, Scope: BetaPolicyScopeAll, UserIDs: []int64{42}},
					{ServiceTier: OpenAIFastTierAny, Action: action, Scope: BetaPolicyScopeAll, UserIDs: []int64{42}},
				}}
				svc := newOpenAIGatewayServiceWithSettings(t, settings)
				ctx := context.WithValue(restrictedOpenAIGroupContext(policy), ctxkey.UserID, int64(42))
				for _, raw := range []string{"", "auto", "default", "flex"} {
					tier, err := svc.resolveOpenAIRequestServiceTier(ctx, account, "gpt-6.1-sol", raw)
					require.NoError(t, err)
					want := "default"
					if raw == "flex" && action != BetaPolicyActionFilter {
						want = "flex"
					}
					require.Equal(t, want, tier)
				}
				require.Empty(t, openAIGroupForcedServiceTier(ctx, account, "gpt-6.1-sol"))
				require.False(t, svc.shouldForceOpenAIFastPriorityForMissingTier(ctx, account, "gpt-6.1-sol"))
			})
		}
	}
}

func TestGroupOpenAIFastPolicyPreservesGlobalBlocks(t *testing.T) {
	svc := newOpenAIGatewayServiceWithSettings(t, &OpenAIFastPolicySettings{Rules: []OpenAIFastPolicyRule{
		{ServiceTier: OpenAIFastTierAny, Action: BetaPolicyActionBlock, Scope: BetaPolicyScopeAll, ErrorMessage: "admin block"},
	}})
	_, err := svc.resolveOpenAIRequestServiceTier(restrictedOpenAIGroupContext(GroupOpenAIFastPolicyDowngrade), &Account{Platform: PlatformOpenAI}, "gpt-5.5", "priority")
	var blocked *OpenAIFastBlockedError
	require.ErrorAs(t, err, &blocked)
	require.Equal(t, "admin block", blocked.Message)
}

func TestGroupOpenAIFastPolicyOnlyUsesTrustedOpenAIGroups(t *testing.T) {
	svc := newOpenAIGatewayServiceWithSettings(t, DefaultOpenAIFastPolicySettings())
	for _, tc := range []struct {
		name     string
		group    *Group
		platform string
		wantDeny bool
	}{
		{name: "composite OpenAI", group: &Group{ID: 7, Hydrated: true, Platform: PlatformComposite}, platform: PlatformOpenAI, wantDeny: true},
		{name: "composite other provider", group: &Group{ID: 7, Hydrated: true, Platform: PlatformComposite}, platform: PlatformGrok},
		{name: "unhydrated", group: &Group{ID: 7, Platform: PlatformOpenAI}, platform: PlatformOpenAI},
		{name: "unsupported group", group: &Group{ID: 7, Hydrated: true, Platform: PlatformAnthropic}, platform: PlatformOpenAI},
		{name: "no group", platform: PlatformOpenAI},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			if tc.group != nil {
				tc.group.Status = StatusActive
				tc.group.OpenAIFastPolicy = GroupOpenAIFastPolicyDeny
				ctx = context.WithValue(ctx, ctxkey.Group, tc.group)
			}
			tier, err := svc.resolveOpenAIRequestServiceTier(ctx, &Account{Platform: tc.platform}, "gpt-5.5", "priority")
			var blocked *OpenAIFastBlockedError
			require.Equal(t, tc.wantDeny, errors.As(err, &blocked))
			if !tc.wantDeny {
				require.NoError(t, err)
				require.Equal(t, "priority", tier)
			}
		})
	}
}

func TestGroupOpenAIFastPolicyCompactRoutingHintUsesStandard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := newOpenAIGatewayServiceWithSettings(t, DefaultOpenAIFastPolicySettings())
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "test-account"}}
	ctx := restrictedOpenAIGroupContext(GroupOpenAIFastPolicyDowngrade)
	body, err := svc.applyOpenAIFastPolicyToBody(ctx, account, "gpt-5.6-sol", []byte(`{"model":"gpt-5.6-sol","input":[],"service_tier":"ultrafast"}`))
	require.NoError(t, err)
	for _, passthrough := range []bool{false, true} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses/compact", bytes.NewReader(body)).WithContext(ctx)
		var req *http.Request
		if passthrough {
			req, err = svc.buildUpstreamRequestOpenAIPassthrough(ctx, c, account, body, "test-token")
		} else {
			req, err = svc.buildUpstreamRequest(ctx, c, account, body, "test-token", false, "", true)
		}
		require.NoError(t, err)
		// Codex represents Standard with a model-only hint, while the JSON
		// body retains the explicit default sentinel.
		require.Equal(t, "model=gpt-5.6-sol", req.Header.Get(openAICodexRoutingHintHeader))
		outbound, readErr := io.ReadAll(req.Body)
		require.NoError(t, readErr)
		require.NoError(t, req.Body.Close())
		require.Equal(t, "default", gjson.GetBytes(outbound, "service_tier").String())
	}
}
