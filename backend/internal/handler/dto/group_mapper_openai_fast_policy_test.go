package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupMapperOpenAIFastPolicyIsAdminOnly(t *testing.T) {
	group := &service.Group{ID: 7, Platform: service.PlatformOpenAI, OpenAIFastPolicy: service.GroupOpenAIFastPolicyDeny}
	userJSON, err := json.Marshal(GroupFromService(group))
	require.NoError(t, err)
	require.NotContains(t, string(userJSON), "openai_fast_policy")
	adminJSON, err := json.Marshal(GroupFromServiceAdmin(group))
	require.NoError(t, err)
	require.Contains(t, string(adminJSON), `"openai_fast_policy":"deny"`)
	group.OpenAIFastPolicy = ""
	require.Equal(t, service.GroupOpenAIFastPolicyAllow, GroupFromServiceAdmin(group).OpenAIFastPolicy)
}
