package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/imroc/req/v3"
	"github.com/stretchr/testify/require"
)

type autoResetClaimHook struct {
	IdempotencyRepository
	afterClaim func()
}

func (h autoResetClaimHook) CreateProcessing(ctx context.Context, r *IdempotencyRecord) (bool, error) {
	created, err := h.IdempotencyRepository.CreateProcessing(ctx, r)
	h.afterClaim()
	return created, err
}

func newAutoResetExpiryFixture(t *testing.T) (*OpenAIQuotaAutoResetService, *autoResetTestAccountRepo, *autoResetTestQuota, time.Time) {
	t.Helper()
	svc, repo, q := newResetThresholdTestFixture(t, nil, 1)
	at := time.Date(2026, 12, 28, 3, 0, 0, 0, time.UTC)
	repo.setExtraForTest("codex_usage_updated_at", at.Format(time.RFC3339))
	repo.setExtraForTest("codex_7d_reset_at", at.Add(time.Hour).Format(time.RFC3339))
	q.usage.FetchedAt = at.Unix()
	q.usage.RateLimit.SecondaryWindow.ResetAt = at.Add(time.Second).Unix()
	q.usage.RateLimit.SecondaryWindow.ResetAfterSeconds = 1
	q.usage.autoResetCandidates = []openAIAutoResetCreditCandidate{{ID: "card", ExpiresAt: at.Add(48 * time.Hour).Format(time.RFC3339)}}
	return svc, repo, q, at
}

func TestAutoResetSkipsElapsedWindowsWithoutRedeeming(t *testing.T) {
	for _, tc := range []struct {
		name                string
		absolute, countdown int64
		onQuery, onClaim    time.Duration
	}{
		{"same second", 0, 3600, 0, 0},
		{"already elapsed", -1, 3600, 0, 0},
		{"elapsed during query", 1, 3600, time.Second, 0},
		{"relative timer expired during query", 0, 1, 2 * time.Second, 0},
		{"elapsed before idempotent callback", 1, 3600, 0, time.Second},
		{"relative timer expired before callback", 0, 1, 0, 2 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, q, at := newAutoResetExpiryFixture(t)
			w := q.usage.RateLimit.SecondaryWindow
			w.ResetAt = at.Unix() + tc.absolute
			w.ResetAfterSeconds = tc.countdown
			if tc.countdown == 1 {
				w.ResetAt = 0
			}
			now := at
			q.onQueryUsage = func() { now = at.Add(tc.onQuery) }
			claims := 0
			svc.idempotency.repo = autoResetClaimHook{svc.idempotency.repo, func() {
				claims++
				now = at.Add(tc.onClaim)
			}}
			for range 2 {
				require.NoError(t, svc.evaluateAccountAt(t.Context(), 501, func() time.Time { return now }))
			}
			if tc.onClaim > 0 {
				require.Equal(t, 1, claims)
			} else {
				require.Zero(t, claims)
			}
			require.EqualValues(t, 1, q.queryCalls.Load(), "no post-reset refresh")
			require.Zero(t, q.resetCalls.Load())
			require.Equal(t, at.Format(time.RFC3339), repo.account.Extra["codex_usage_updated_at"])
			state := repo.stateForTest()
			require.Equal(t, OpenAIAutoResetStatusAvailable, state.Status)
			require.Equal(t, 1, state.AvailableCount)
			require.Empty(t, state.TriggerWindow)
			require.Empty(t, state.ErrorCode)
			require.Empty(t, state.LastResultAt)
			require.Empty(t, state.AttemptCycleHash)
			require.Empty(t, state.AttemptCreditHash)
		})
	}
}

func TestAutoResetOnlyRemainingThresholdCanTrigger(t *testing.T) {
	for _, tc := range []struct {
		name          string
		short, weekly int64
		want          string
	}{
		{"weekly only", 1, 60, "7d"},
		{"short only", 60, 1, "5h"},
		{"both live", 60, 60, "5h+7d"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, q, at := newAutoResetExpiryFixture(t)
			q.usage.RateLimit.PrimaryWindow = &OpenAIRateLimitWindow{
				UsedPercent: 99, LimitWindowSeconds: 18000, ResetAt: at.Unix() + tc.short, ResetAfterSeconds: tc.short,
			}
			q.usage.RateLimit.SecondaryWindow.ResetAt = at.Unix() + tc.weekly
			q.usage.RateLimit.SecondaryWindow.ResetAfterSeconds = tc.weekly
			now := at
			svc.idempotency.repo = autoResetClaimHook{svc.idempotency.repo, func() { now = at.Add(time.Second) }}
			for range 2 {
				require.NoError(t, svc.evaluateAccountAt(t.Context(), 501, func() time.Time { return now }))
				require.Equal(t, OpenAIAutoResetStatusSuccess, repo.stateForTest().Status)
				require.Equal(t, tc.want, repo.stateForTest().TriggerWindow)
			}
			require.EqualValues(t, 1, q.resetCalls.Load(), "previous redemption must replay")
		})
	}
}

func TestAutoResetRechecksOptInAndPreservesPriorAttempt(t *testing.T) {
	svc, repo, q, at := newAutoResetExpiryFixture(t)
	cycle := shortOpenAIAutoResetHash(openAIAutoResetCycleSeed(q.usage))
	card := shortOpenAIAutoResetHash("card")
	repo.setExtraForTest(OpenAIAutoResetCreditStateExtraKey, &OpenAIAutoResetCreditState{
		Status: OpenAIAutoResetStatusFailed, AttemptCycleHash: cycle, AttemptCreditHash: card,
	})
	svc.idempotency.cfg.FailedRetryBackoff = 0
	hook := autoResetClaimHook{svc.idempotency.repo, func() {
		repo.setExtraForTest(OpenAIAutoResetCredit7dDisabledExtraKey, true)
	}}
	svc.idempotency.repo = hook
	clock := func() time.Time { return at }
	require.NoError(t, svc.evaluateAccountAt(t.Context(), 501, clock))
	require.Zero(t, q.resetCalls.Load())
	state := repo.stateForTest()
	require.Equal(t, OpenAIAutoResetStatusAvailable, state.Status)
	require.Equal(t, cycle, state.AttemptCycleHash)
	require.Equal(t, card, state.AttemptCreditHash)
	// A skipped callback did not redeem a credit or cache an eight-day success.
	repo.setExtraForTest(OpenAIAutoResetCredit7dDisabledExtraKey, false)
	svc.idempotency.repo = hook.IdempotencyRepository
	require.NoError(t, svc.evaluateAccountAt(t.Context(), 501, clock))
	require.EqualValues(t, 1, q.resetCalls.Load())
	require.Equal(t, "card", q.resetArgs[0][0])
}

func TestAutoResetExpiryDoesNotOverwriteAnotherWorker(t *testing.T) {
	for _, status := range []string{OpenAIAutoResetStatusSuccess, OpenAIAutoResetStatusResetting} {
		t.Run(status, func(t *testing.T) {
			svc, repo, q, at := newAutoResetExpiryFixture(t)
			now := at
			other := &OpenAIAutoResetCreditState{
				Status: status, TriggerWindow: "5h", AttemptCreditHash: "prior-card", AttemptCycleHash: "prior-cycle",
			}
			svc.idempotency.repo = autoResetClaimHook{svc.idempotency.repo, func() {
				now = at.Add(time.Second)
				repo.setExtraForTest(OpenAIAutoResetCreditStateExtraKey, other)
			}}
			require.NoError(t, svc.evaluateAccountAt(t.Context(), 501, func() time.Time { return now }))
			require.Zero(t, q.resetCalls.Load())
			require.Equal(t, other, repo.stateForTest())
		})
	}
}

// Exercise the real HTTP client while keeping the query and recovery paths local.
type autoResetExpiryHTTPQuota struct {
	*autoResetTestQuota
	client *OpenAIQuotaService
}

func (q autoResetExpiryHTTPQuota) ResetCreditTargeted(ctx context.Context, id int64, credit, request string) (*OpenAIQuotaResetResult, error) {
	return q.client.ResetCreditTargeted(ctx, id, credit, request)
}

func TestAutoResetChecksExpiryBeforeEachHTTPAttempt(t *testing.T) {
	for _, duringRetry := range []bool{false, true} {
		name := "during credential preparation"
		if duringRetry {
			name = "before retry after task recovery"
		}
		t.Run(name, func(t *testing.T) {
			svc, repo, q, at := newAutoResetExpiryFixture(t)
			_, key := newTestAgentIdentityKey(t)
			account := repo.account
			account.Credentials = map[string]any{
				"chatgpt_account_id": "fixture", "auth_mode": OpenAIAuthModeAgentIdentity,
				"agent_runtime_id": "runtime-test", "agent_private_key": key, "task_id": "task-test",
			}
			httpRepo := &stubQuotaAccountRepo{accounts: map[int64]*Account{account.ID: account}}
			var posts atomic.Int32
			var elapsed atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/backend-api/wham/rate-limit-reset-credits/consume" {
					posts.Add(1)
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = w.Write([]byte(`{"error":{"code":"invalid_task_id"}}`))
					return
				}
				elapsed.Store(true)
				_, _ = w.Write([]byte(`{"task_id":"task-recovered"}`))
			}))
			defer srv.Close()
			oldBase := openAIAgentIdentityAuthAPIBaseURL
			openAIAgentIdentityAuthAPIBaseURL = srv.URL
			t.Cleanup(func() { openAIAgentIdentityAuthAPIBaseURL = oldBase })
			factory := func(proxy string) (*req.Client, error) {
				if !duringRetry {
					elapsed.Store(true)
				}
				return newQuotaRedirectingFactory(srv)(proxy)
			}
			svc.quota = autoResetExpiryHTTPQuota{q, NewOpenAIQuotaService(httpRepo, nil, nil, factory, nil)}
			require.NoError(t, svc.evaluateAccountAt(t.Context(), account.ID, func() time.Time {
				if elapsed.Load() {
					return at.Add(time.Second)
				}
				return at
			}))
			if duringRetry {
				require.EqualValues(t, 1, posts.Load(), "the initial 401 must not be retried after expiry")
				require.Equal(t, "task-recovered", account.GetCredential("task_id"))
			} else {
				require.Zero(t, posts.Load())
			}
			require.Equal(t, OpenAIAutoResetStatusAvailable, repo.stateForTest().Status)
			require.EqualValues(t, 1, q.queryCalls.Load())
		})
	}
}
