package service

import (
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	GroupOpenAIFastPolicyAllow     = "allow"
	GroupOpenAIFastPolicyDowngrade = "downgrade"
	GroupOpenAIFastPolicyDeny      = "deny"
)

// NormalizeGroupOpenAIFastPolicy makes legacy groups and cached snapshots that
// predate the policy field retain their existing, unrestricted behavior.
func NormalizeGroupOpenAIFastPolicy(policy string) string {
	switch strings.ToLower(strings.TrimSpace(policy)) {
	case GroupOpenAIFastPolicyDowngrade:
		return GroupOpenAIFastPolicyDowngrade
	case GroupOpenAIFastPolicyDeny:
		return GroupOpenAIFastPolicyDeny
	default:
		return GroupOpenAIFastPolicyAllow
	}
}

// Administrative writes reject unknown values rather than silently removing a
// requested restriction. Empty input is accepted for compatibility with older clients.
func validateGroupOpenAIFastPolicy(policy string) error {
	switch strings.ToLower(strings.TrimSpace(policy)) {
	case "", GroupOpenAIFastPolicyAllow, GroupOpenAIFastPolicyDowngrade, GroupOpenAIFastPolicyDeny:
		return nil
	default:
		return infraerrors.BadRequest("INVALID_OPENAI_FAST_POLICY", "openai_fast_policy must be allow, downgrade, or deny")
	}
}
