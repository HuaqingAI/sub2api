package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestAdminBulkUpdateOllamaPricingUsesEffectiveModelMapping(t *testing.T) {
	tests := []struct {
		name     string
		mode     string
		stored   map[string]any
		incoming map[string]any
		unpriced string
		missing  bool
	}{
		{
			name: "append ignores unpriced conflicting target", mode: "append",
			stored:   map[string]any{"alias": "gpt-oss:120b"},
			incoming: map[string]any{"alias": "totally-unpriced-model"},
		},
		{
			name: "append retains malformed values instead of bypassing the pricing gate", mode: "append",
			stored:   map[string]any{"alias": 123},
			incoming: map[string]any{"alias": "gpt-oss:120b"},
			missing:  true,
		},
		{
			name: "append checks retained aliases", mode: "append",
			stored:   map[string]any{"old": "totally-unpriced-model"},
			incoming: map[string]any{"new": "gpt-oss:120b"},
			unpriced: "totally-unpriced-model",
		},
		{
			name: "replace aliases checks retained whitelist", mode: "replace_mappings",
			stored:   map[string]any{"totally-unpriced-model": "totally-unpriced-model"},
			incoming: map[string]any{"new": "gpt-oss:120b"},
			unpriced: "totally-unpriced-model",
		},
		{
			name: "clearing aliases keeps priced whitelist", mode: "replace_mappings",
			stored:   map[string]any{"gpt-oss:120b": "gpt-oss:120b", "old": "qwen3.5:397b"},
			incoming: map[string]any{},
		},
		{
			name: "replace aliases removes unpriced old alias", mode: "replace_mappings",
			stored:   map[string]any{"gpt-oss:120b": "gpt-oss:120b", "old": "totally-unpriced-model"},
			incoming: map[string]any{"new": "qwen3.5:397b"},
		},
		{
			name: "replace removes the old whitelist", mode: "replace",
			stored:   map[string]any{"totally-unpriced-model": "totally-unpriced-model"},
			incoming: map[string]any{"new": "gpt-oss:120b"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newOllamaGateAdminRepoStub()
			svc := &adminServiceImpl{accountRepo: repo, billingService: NewBillingService(&config.Config{}, nil)}
			account := seedOllamaGateAccount(t, repo, func(a *Account) {
				a.Credentials["model_mapping"] = tt.stored
				a.Extra = map[string]any{OllamaCloudAllowedModelsExtraKey: []string{"gpt-oss:120b"}}
			})
			_, err := svc.BulkUpdateAccounts(context.Background(), &BulkUpdateAccountsInput{
				AccountIDs:       []int64{account.ID},
				ModelMappingMode: tt.mode,
				Credentials:      map[string]any{"model_mapping": tt.incoming},
				// The frontend clears the legacy Ollama whitelist when editing mappings.
				Extra: map[string]any{OllamaCloudAllowedModelsExtraKey: nil},
			})
			if tt.unpriced != "" || tt.missing {
				if tt.unpriced != "" {
					requireModelPricingMissing(t, err, tt.unpriced)
				} else {
					requireModelPricingMissing(t, err)
				}
				require.Empty(t, repo.bulkUpdates)
			} else {
				require.NoError(t, err)
				require.Len(t, repo.bulkUpdates, 1)
				require.Equal(t, tt.mode, repo.bulkUpdates[0].ModelMappingMode)
			}
			require.Equal(t, tt.stored, account.Credentials["model_mapping"], "preflight must not mutate the current mapping")
		})
	}
}
