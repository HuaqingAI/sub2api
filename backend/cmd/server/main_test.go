package main

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestParseShutdownTimeout(t *testing.T) {
	for _, tt := range []struct {
		name    string
		raw     string
		seconds int
		want    time.Duration
		warn    bool
	}{
		{"empty uses default", "", 0, 5 * time.Second, false},
		{"whitespace uses default", "  ", 5, 5 * time.Second, false},
		{"parses seconds", "300s", 5, 300 * time.Second, false},
		{"parses compound duration", " 1m30s ", 30, 90 * time.Second, false},
		{"preserves fractional seconds", "250ms", 5, 250 * time.Millisecond, false},
		{"blank respects configured seconds", " ", 30, 30 * time.Second, false},
		{"invalid duration uses default", "not-a-duration", 30, 5 * time.Second, true},
		{"zero duration uses default", "0s", 30, 5 * time.Second, true},
		{"negative duration uses default", "-1s", 30, 5 * time.Second, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SHUTDOWN_TIMEOUT", tt.raw)
			var logs bytes.Buffer
			prev := slog.Default()
			t.Cleanup(func() { slog.SetDefault(prev) })
			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			cfg := config.ServerConfig{ShutdownTimeoutSeconds: tt.seconds}
			require.Equal(t, tt.want, cfg.ShutdownTimeout())
			if tt.warn {
				require.Contains(t, logs.String(), "Invalid SHUTDOWN_TIMEOUT")
			} else {
				require.Empty(t, logs.String())
			}
		})
	}
}
