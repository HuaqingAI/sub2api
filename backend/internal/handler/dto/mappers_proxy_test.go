package dto

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestProxyWithAccountCountFromServicePreservesLatencyCheckedAt(t *testing.T) {
	checkedAt := time.Date(2026, 12, 2, 1, 2, 3, 0, time.UTC)
	qualityCheckedAt := checkedAt.Add(30 * time.Minute).Unix()
	proxy := &service.ProxyWithAccountCount{
		Proxy:          service.Proxy{Password: "admin-only-secret"},
		LatencyChecked: &checkedAt,
		NodeCheckedAt:  &checkedAt,
		QualityChecked: &qualityCheckedAt,
	}
	for _, tt := range []struct {
		name        string
		value       any
		hasPassword bool
	}{
		{name: "user", value: ProxyWithAccountCountFromService(proxy)},
		{name: "admin", value: ProxyWithAccountCountFromServiceAdmin(proxy), hasPassword: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			payload, err := json.Marshal(tt.value)
			require.NoError(t, err)
			var decoded map[string]any
			require.NoError(t, json.Unmarshal(payload, &decoded))
			require.Equal(t, checkedAt.Format(time.RFC3339), decoded["latency_checked_at"])
			require.Equal(t, decoded["node_checked_at"], decoded["latency_checked_at"])
			require.Equal(t, float64(qualityCheckedAt), decoded["quality_checked"])
			require.Equal(t, tt.hasPassword, decoded["password"] == "admin-only-secret")
		})
	}
}
