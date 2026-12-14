package admin

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupRequestOpenAIFastPolicyPartialUpdate(t *testing.T) {
	var create CreateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"openai_fast_policy":"downgrade"}`), &create))
	require.Equal(t, "downgrade", create.OpenAIFastPolicy)
	var update UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{}`), &update))
	require.Nil(t, update.OpenAIFastPolicy)
	require.NoError(t, json.Unmarshal([]byte(`{"openai_fast_policy":""}`), &update))
	require.NotNil(t, update.OpenAIFastPolicy)
	require.Empty(t, *update.OpenAIFastPolicy)
	require.NoError(t, json.Unmarshal([]byte(`{"openai_fast_policy":"deny"}`), &update))
	require.Equal(t, "deny", *update.OpenAIFastPolicy)
}
