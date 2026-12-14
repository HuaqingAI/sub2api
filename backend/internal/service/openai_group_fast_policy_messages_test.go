//go:build unit

package service

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGroupOpenAIFastPolicyMessagesRawChatFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, policy := range []string{GroupOpenAIFastPolicyDowngrade, GroupOpenAIFastPolicyDeny} {
		for _, fast := range []string{"omitted", "body", "beta"} {
			t.Run(policy+"/"+fast, func(t *testing.T) {
				body := []byte(`{"model":"gpt-5.4","max_tokens":32,"messages":[{"role":"user","content":"hello"}],"stream":false}`)
				if fast == "body" {
					body = []byte(`{"model":"gpt-5.4","max_tokens":32,"messages":[{"role":"user","content":"hello"}],"service_tier":"ultrafast","stream":false}`)
				}
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				ctx := restrictedOpenAIGroupContext(policy)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body)).WithContext(ctx)
				c.Request.Header.Set("Content-Type", "application/json")
				if fast == "beta" {
					c.Request.Header.Set("anthropic-beta", claude.BetaFastMode)
				}
				upstream := &httpUpstreamRecorder{resp: &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"id":"chatcmpl_policy","object":"chat.completion","model":"gpt-5.4","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`)),
				}}
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
				result, err := svc.ForwardAsAnthropic(ctx, c, forceChatMessagesFallbackAccount(), body, "", "")
				if policy == GroupOpenAIFastPolicyDeny && fast != "omitted" {
					var blocked *OpenAIFastBlockedError
					require.ErrorAs(t, err, &blocked)
					require.Equal(t, http.StatusForbidden, recorder.Code)
					require.Nil(t, upstream.lastBody, "denied requests must not reach the upstream")
					return
				}
				require.NoError(t, err)
				require.Equal(t, "default", gjson.GetBytes(upstream.lastBody, "service_tier").String())
				require.NotNil(t, result.ServiceTier)
				require.Equal(t, "default", *result.ServiceTier, "usage context must reflect the outbound Standard tier")
			})
		}
	}
}
