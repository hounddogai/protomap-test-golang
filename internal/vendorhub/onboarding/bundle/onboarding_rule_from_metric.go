package bundle

import (
	onboardingledger "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/ledger"
)

func SummarizeOnboardingMetricsForRule(items []*onboardingledger.OnboardingMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveOnboardingRulesFromMetric(items []*onboardingledger.OnboardingMetric) []*OnboardingRule {
	out := []*OnboardingRule{}
	for _, item := range items {
		derived := NewOnboardingRule(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeOnboardingRule(item *OnboardingRule) string {
	return onboardingledger.NormalizeOnboardingOverrideCode(item.Code)
}
