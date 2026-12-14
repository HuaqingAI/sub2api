package service

import (
	"context"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
)

// openAIGroupFastPolicy only trusts an authenticated group and applies its
// restrictions to OpenAI accounts, including those in composite groups.
func openAIGroupFastPolicy(ctx context.Context, account *Account) string {
	if ctx == nil || account == nil || !account.IsOpenAI() {
		return GroupOpenAIFastPolicyAllow
	}
	group, _ := ctx.Value(ctxkey.Group).(*Group)
	if !IsGroupContextValid(group) || !groupSupportsOpenAIFast(group.Platform) {
		return GroupOpenAIFastPolicyAllow
	}
	return NormalizeGroupOpenAIFastPolicy(group.OpenAIFastPolicy)
}

// resolveOpenAIRequestServiceTier is shared by native HTTP forwarding, JSON
// compatibility bridges and every WebSocket response.create. Empty means the
// field should be absent. Group restrictions cannot be overridden by either
// group-forced tiers or global/user-specific force_priority rules.
func (s *OpenAIGatewayService) resolveOpenAIRequestServiceTier(ctx context.Context, account *Account, model, rawTier string) (string, error) {
	policy := openAIGroupFastPolicy(ctx, account)
	restricted := policy != GroupOpenAIFastPolicyAllow
	tier := normalizedOpenAIServiceTierValue(rawTier)
	if restricted {
		switch tier {
		case OpenAIFastTierPriority, OpenAIFastTierUltrafast:
			if policy == GroupOpenAIFastPolicyDeny {
				return rawTier, &OpenAIFastBlockedError{Message: "this group does not allow OpenAI Fast or Ultra Fast; disable Fast mode and retry"}
			}
			rawTier = "default"
		case "", "auto":
			// Explicitly select Standard instead of allowing an upstream project
			// default or auto selection to re-enable an accelerated tier.
			if rawTier == "" || tier == "auto" {
				rawTier = "default"
			}
		}
	} else if forced := openAIGroupForcedServiceTier(ctx, account, model); forced != "" {
		rawTier = forced
	}
	if rawTier == "" {
		if s.shouldForceOpenAIFastPriorityForMissingTier(ctx, account, model) {
			return OpenAIFastTierPriority, nil
		}
		return "", nil
	}
	tier = normalizedOpenAIServiceTierValue(rawTier)
	if tier == "" {
		// Enum validation is handled at ingress; preserve legacy helper behavior
		// for unknown values rather than silently interpreting them as Fast.
		return rawTier, nil
	}
	action, message := s.evaluateOpenAIFastPolicy(ctx, account, model, tier)
	switch action {
	case BetaPolicyActionBlock:
		if message == "" {
			message = fmt.Sprintf("openai service_tier=%s is not allowed for model %s", tier, model)
		}
		return rawTier, &OpenAIFastBlockedError{Message: message}
	case BetaPolicyActionFilter:
		if restricted {
			return "default", nil
		}
		return "", nil
	case OpenAIFastPolicyActionForcePriority:
		if !restricted {
			return OpenAIFastTierPriority, nil
		}
	}
	return tier, nil
}
