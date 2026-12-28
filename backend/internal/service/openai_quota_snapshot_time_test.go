package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCodexSnapshotWindowMapping(t *testing.T) {
	intValue := func(n int) *int { return &n }
	for _, tc := range []struct {
		name               string
		primary, secondary *int
		primaryShort       bool
	}{
		{"short first", intValue(300), intValue(10080), true},
		{"weekly first", intValue(10080), intValue(300), false},
		{"primary short boundary", intValue(360), nil, true},
		{"primary long boundary", intValue(361), nil, false},
		{"secondary short boundary", nil, intValue(360), false},
		{"secondary long boundary", nil, intValue(361), true},
		{"unknown lengths", nil, nil, false},
		{"zero primary", intValue(0), intValue(10080), true},
		{"zero secondary", intValue(10080), intValue(0), false},
		{"equal lengths", intValue(300), intValue(300), false},
		{"both zero", intValue(0), intValue(0), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, s := 2.5, 8.5
			snapshot := &OpenAICodexUsageSnapshot{
				PrimaryWindowMinutes: tc.primary, PrimaryUsedPercent: &p, PrimaryResetAfterSeconds: intValue(123),
				SecondaryWindowMinutes: tc.secondary, SecondaryUsedPercent: &s, SecondaryResetAfterSeconds: intValue(789),
			}
			want := &NormalizedCodexLimits{
				Window5hMinutes: tc.primary, Used5hPercent: &p, Reset5hSeconds: intValue(123),
				Window7dMinutes: tc.secondary, Used7dPercent: &s, Reset7dSeconds: intValue(789),
			}
			if !tc.primaryShort {
				want.Window5hMinutes, want.Window7dMinutes = want.Window7dMinutes, want.Window5hMinutes
				want.Used5hPercent, want.Used7dPercent = want.Used7dPercent, want.Used5hPercent
				want.Reset5hSeconds, want.Reset7dSeconds = want.Reset7dSeconds, want.Reset5hSeconds
			}
			require.Equal(t, want, snapshot.Normalize())
		})
	}
}

func TestOpenAIQuotaUsagePreservesObservedTimeAndAbsoluteReset(t *testing.T) {
	fetched := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	short := &OpenAIRateLimitWindow{UsedPercent: 3, LimitWindowSeconds: 18000, ResetAfterSeconds: 750, ResetAt: fetched.Add(12 * time.Minute).Unix()}
	weekly := &OpenAIRateLimitWindow{UsedPercent: 42, LimitWindowSeconds: 604800, ResetAfterSeconds: 87000, ResetAt: fetched.Add(24 * time.Hour).Unix()}
	for _, tc := range []struct {
		name               string
		primary, secondary *OpenAIRateLimitWindow
	}{
		{"short first", short, weekly},
		{"weekly first", weekly, short},
		{"weekly only", weekly, nil},
		{"secondary weekly only", nil, weekly},
		{"zero short", &OpenAIRateLimitWindow{}, weekly},
	} {
		t.Run(tc.name, func(t *testing.T) {
			usage := &OpenAIQuotaUsage{FetchedAt: fetched.Unix(), RateLimit: &OpenAIRateLimit{PrimaryWindow: tc.primary, SecondaryWindow: tc.secondary}}
			got := buildOpenAIAutoResetUsageUpdates(usage, fetched.Add(3*time.Hour))
			require.Equal(t, fetched.Format(time.RFC3339), got["codex_usage_updated_at"])
			require.Equal(t, "2026-12-29T01:00:00Z", got["codex_7d_reset_at"])
			require.Equal(t, 87000, got["codex_7d_reset_after_seconds"], "keep contradictory countdown evidence")
			require.Equal(t, 42.0, got["codex_7d_used_percent"])
			if tc.primary == short || tc.secondary == short {
				require.Equal(t, "2026-12-28T01:12:00Z", got["codex_5h_reset_at"])
				require.Equal(t, 750, got["codex_5h_reset_after_seconds"])
			} else if tc.primary == nil || tc.secondary == nil {
				require.NotContains(t, got, "codex_5h_reset_at")
			} else {
				require.Equal(t, 0, got["codex_5h_window_minutes"])
				require.Equal(t, 0, got["codex_5h_reset_after_seconds"])
			}
			require.Equal(t, got, buildOpenAIAutoResetUsageUpdates(usage, fetched.Add(-5*time.Second)))
		})
	}
}

func TestOpenAIQuotaUsageElapsedResetBeatsPositiveCountdown(t *testing.T) {
	now := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	for _, reset := range []time.Time{now.Add(-time.Hour), now} {
		w := &OpenAIRateLimitWindow{UsedPercent: 99, LimitWindowSeconds: 604800, ResetAfterSeconds: 3600, ResetAt: reset.Unix()}
		usage := &OpenAIQuotaUsage{FetchedAt: now.Unix(), RateLimit: &OpenAIRateLimit{PrimaryWindow: w}}
		got := buildOpenAIAutoResetUsageUpdates(usage, now)
		require.Equal(t, reset.Format(time.RFC3339), got["codex_7d_reset_at"])
		require.Equal(t, 3600, got["codex_7d_reset_after_seconds"])
		require.False(t, openAIQuotaWindowResetPending(got, "7d", now))
	}
}

func TestOpenAIQuotaUsageInvalidTimeFallback(t *testing.T) {
	now := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	w := &OpenAIRateLimitWindow{LimitWindowSeconds: 604800, ResetAfterSeconds: 3600}
	usage := &OpenAIQuotaUsage{RateLimit: &OpenAIRateLimit{PrimaryWindow: w}}
	for _, fetched := range []int64{0, -1, now.UnixMilli(), now.Add(48 * time.Hour).Unix()} {
		usage.FetchedAt = fetched
		for _, reset := range []int64{0, -1, now.Add(-8 * 24 * time.Hour).Unix(), now.UnixMilli(), now.Add(8 * 24 * time.Hour).Unix(), 1<<63 - 1} {
			w.ResetAt = reset
			got := buildOpenAIAutoResetUsageUpdates(usage, now)
			require.Equal(t, now.Format(time.RFC3339), got["codex_usage_updated_at"])
			require.Equal(t, now.Add(time.Hour).Format(time.RFC3339), got["codex_7d_reset_at"])
		}
	}
	usage.FetchedAt = now.Add(-3 * time.Hour).Unix()
	w.ResetAt = 0
	got := buildOpenAIAutoResetUsageUpdates(usage, now)
	require.Equal(t, now.Add(-2*time.Hour).Format(time.RFC3339), got["codex_7d_reset_at"])
	require.True(t, openAIAutoResetSnapshotStale(got, now))
}

func TestOpenAIQuotaUsagePersistenceDoesNotRefetchOrReset(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	fetched := now.Add(-3 * time.Hour)
	usage := &OpenAIQuotaUsage{
		FetchedAt: fetched.Unix(),
		RateLimit: &OpenAIRateLimit{PrimaryWindow: &OpenAIRateLimitWindow{
			UsedPercent: 2, LimitWindowSeconds: 604800, ResetAfterSeconds: 3600, ResetAt: fetched.Add(time.Hour).Unix(),
		}},
	}
	repo := &autoResetTestAccountRepo{account: &Account{ID: 1, Status: StatusActive, Schedulable: true}}
	quota := &autoResetTestQuota{}
	svc := &OpenAIQuotaAutoResetService{accountRepo: repo, quota: quota}
	updates, err := svc.persistFreshUsage(context.Background(), 1, usage, now)
	require.NoError(t, err)
	require.Equal(t, repo.account.Extra, updates)
	require.Zero(t, quota.queryCalls.Load())
	require.Zero(t, quota.resetCalls.Load())
	require.True(t, repo.account.Schedulable)
	require.Equal(t, StatusActive, repo.account.Status)
	require.Equal(t, fetched.Format(time.RFC3339), repo.account.Extra["codex_usage_updated_at"])
	require.Equal(t, fetched.Add(time.Hour).Format(time.RFC3339), repo.account.Extra["codex_7d_reset_at"])
	require.True(t, openAIAutoResetSnapshotStale(repo.account.Extra, now))
}
