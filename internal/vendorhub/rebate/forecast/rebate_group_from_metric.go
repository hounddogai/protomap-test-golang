package forecast

import (
	onboardingledger "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/ledger"
)

func SummarizeOnboardingMetricsForGroup(items []*onboardingledger.OnboardingMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveRebateGroupsFromMetric(items []*onboardingledger.OnboardingMetric) []*RebateGroup {
	out := []*RebateGroup{}
	for _, item := range items {
		derived := NewRebateGroup(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreRebateGroup(item *RebateGroup) float64 {
	return onboardingledger.OnboardingLedgerWeight(4, true)
}
