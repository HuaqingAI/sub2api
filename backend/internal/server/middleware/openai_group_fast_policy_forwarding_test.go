package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Exercise authentication, trusted group propagation, native Responses forwarding,
// and the actual outbound body together. Sharing a user and upstream account across
// the groups proves the restriction belongs to the selected API key's group.
func TestAPIKeyAuthEnforcesGroupOpenAIFastPolicy(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, globalForce := range []bool{false, true} {
		name := "without_global_upgrade"
		if globalForce {
			name = "with_global_upgrade"
		}
		t.Run(name, func(t *testing.T) {
			var upstreamCalls atomic.Int32
			upstreamBodies := make(chan []byte, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					http.Error(w, "read request body", http.StatusInternalServerError)
					return
				}
				upstreamCalls.Add(1)
				upstreamBodies <- body
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"resp_group_fast","object":"response","model":"gpt-6.1-sol","status":"completed","usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`))
			}))
			defer upstream.Close()

			settings := service.DefaultOpenAIFastPolicySettings()
			if globalForce {
				settings.Rules = []service.OpenAIFastPolicyRule{
					{ServiceTier: service.OpenAIFastTierAny, Action: service.OpenAIFastPolicyActionForcePriority, Scope: service.BetaPolicyScopeAll, UserIDs: []int64{42}},
					{ServiceTier: service.OpenAIFastTierMissing, Action: service.OpenAIFastPolicyActionForcePriority, Scope: service.BetaPolicyScopeAll},
				}
			}
			settingsJSON, err := json.Marshal(settings)
			require.NoError(t, err)
			cfg := &config.Config{RunMode: config.RunModeSimple}
			cfg.Security.URLAllowlist.Enabled = false
			cfg.Security.URLAllowlist.AllowInsecureHTTP = true
			settingService := service.NewSettingService(&openAIFastPolicyForwardingSettingRepo{value: string(settingsJSON)}, cfg)
			gateway := service.NewOpenAIGatewayService(
				nil, nil, nil, nil, nil, nil, nil, cfg,
				nil, nil, nil, nil, nil, &openAIFastPolicyForwardingHTTPUpstream{client: upstream.Client()},
				nil, nil, nil, nil, nil, nil, settingService, nil,
			)

			apiKeys := make(map[string]*service.APIKey, 3)
			for i, policy := range []string{service.GroupOpenAIFastPolicyAllow, service.GroupOpenAIFastPolicyDowngrade, service.GroupOpenAIFastPolicyDeny} {
				groupID := int64(101 + i)
				group := &service.Group{
					ID: groupID, Name: policy, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true,
					OpenAIFastPolicy: policy,
					// Conflicting legacy forcing must never override a restriction.
					ForceOpenAIFast: policy != service.GroupOpenAIFastPolicyAllow, ForceOpenAIUltrafast: policy != service.GroupOpenAIFastPolicyAllow,
				}
				key := "key-group-" + policy
				apiKeys[key] = newOpenAIFastPolicyForwardingAPIKey(int64(i+1), key, 42, groupID, group)
			}
			keyService := service.NewAPIKeyService(&openAIFastPolicyForwardingAPIKeyRepo{apiKeys: apiKeys}, nil, nil, nil, nil, nil, cfg)
			account := &service.Account{
				ID: 900, Name: "shared-upstream", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
				Status: service.StatusActive, Schedulable: true, Concurrency: 1,
				Credentials: map[string]any{"api_key": "sk-test", "base_url": upstream.URL},
				Extra:       map[string]any{"use_responses_api": true},
			}
			router := gin.New()
			router.Use(gin.HandlerFunc(NewAPIKeyAuthMiddleware(keyService, nil, cfg)))
			// Production gateway routes reject ambiguous fields before forwarding.
			// Keep that guard in the test chain so gjson/encoding/json differences
			// cannot hide Fast in a second service_tier declaration.
			router.Use(RejectConflictingRequestFields())
			router.POST("/v1/responses", func(c *gin.Context) {
				body, err := io.ReadAll(c.Request.Body)
				if err != nil {
					c.Status(http.StatusBadRequest)
					return
				}
				service.SetOpenAIClientTransport(c, service.OpenAIClientTransportHTTP)
				if _, err := gateway.Forward(c.Request.Context(), c, account, body); err != nil && !c.Writer.Written() {
					c.Status(http.StatusBadGateway)
				}
			})

			for _, requestedTier := range []string{"fast", "priority", "ultrafast", "", "auto", "default", "flex"} {
				for _, policy := range []string{service.GroupOpenAIFastPolicyDowngrade, service.GroupOpenAIFastPolicyDeny, service.GroupOpenAIFastPolicyAllow} {
					tierName := requestedTier
					if tierName == "" {
						tierName = "omitted"
					}
					t.Run(policy+"/"+tierName, func(t *testing.T) {
						body := map[string]any{"model": "gpt-6.1-sol", "stream": false, "input": "hi"}
						if requestedTier != "" {
							body["service_tier"] = requestedTier
						}
						payload, err := json.Marshal(body)
						require.NoError(t, err)
						request := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(payload))
						request.Header.Set("Content-Type", "application/json")
						request.Header.Set("x-api-key", "key-group-"+policy)
						before := upstreamCalls.Load()
						response := httptest.NewRecorder()
						router.ServeHTTP(response, request)

						fast := requestedTier == "fast" || requestedTier == "priority" || requestedTier == "ultrafast"
						if policy == service.GroupOpenAIFastPolicyDeny && fast {
							require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
							require.Equal(t, "permission_error", gjson.Get(response.Body.String(), "error.type").String())
							require.Contains(t, gjson.Get(response.Body.String(), "error.message").String(), "this group")
							require.Equal(t, before, upstreamCalls.Load(), "denied request must not reach upstream")
							return
						}

						require.Equal(t, http.StatusOK, response.Code, response.Body.String())
						require.Equal(t, before+1, upstreamCalls.Load())
						var outbound []byte
						select {
						case outbound = <-upstreamBodies:
						default:
							t.Fatal("successful request did not reach upstream")
						}
						wantTier := requestedTier
						if policy == service.GroupOpenAIFastPolicyAllow {
							if globalForce || requestedTier == "fast" {
								wantTier = service.OpenAIFastTierPriority
							}
						} else if fast || requestedTier == "" || requestedTier == "auto" {
							wantTier = "default"
						}
						require.Equal(t, wantTier, gjson.GetBytes(outbound, "service_tier").String(), string(outbound))
						if policy != service.GroupOpenAIFastPolicyAllow {
							require.True(t, gjson.GetBytes(outbound, "service_tier").Exists(), "restricted requests must explicitly choose their tier")
						}
					})
				}
			}

			for _, tiers := range []struct {
				name string
				body string
			}{
				{name: "standard_then_priority", body: `{"model":"gpt-6.1-sol","input":"hi","service_tier":"default","service_tier":"priority"}`},
				{name: "priority_then_standard", body: `{"model":"gpt-6.1-sol","input":"hi","service_tier":"priority","service_tier":"default"}`},
				{name: "standard_then_ultrafast", body: `{"model":"gpt-6.1-sol","input":"hi","service_tier":"default","service_tier":"ultrafast"}`},
				{name: "escaped_tier", body: `{"model":"gpt-6.1-sol","input":"hi","service_tier":"default","service_\u0074ier":"priority"}`},
				{name: "case_folded_tier", body: `{"model":"gpt-6.1-sol","input":"hi","service_tier":"default","SERVICE_TIER":"priority"}`},
			} {
				for _, policy := range []string{service.GroupOpenAIFastPolicyDowngrade, service.GroupOpenAIFastPolicyDeny} {
					t.Run(policy+"/duplicate/"+tiers.name, func(t *testing.T) {
						request := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewBufferString(tiers.body))
						request.Header.Set("Content-Type", "application/json")
						request.Header.Set("x-api-key", "key-group-"+policy)
						before := upstreamCalls.Load()
						response := httptest.NewRecorder()
						router.ServeHTTP(response, request)
						require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
						require.Equal(t, "invalid_request_error", gjson.Get(response.Body.String(), "error.type").String())
						require.Contains(t, gjson.Get(response.Body.String(), "error.message").String(), "more than once")
						require.Equal(t, before, upstreamCalls.Load(), "ambiguous tier request must not reach upstream")
					})
				}
			}
		})
	}
}
