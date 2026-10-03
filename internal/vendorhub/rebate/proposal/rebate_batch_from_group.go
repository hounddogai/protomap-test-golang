package proposal

import (
	onboardingestimate "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/estimate"
)

func SummarizeWeightedOnboardingGroupsForBatch(items []*onboardingestimate.WeightedOnboardingGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveRebateBatchesFromGroup(items []*onboardingestimate.WeightedOnboardingGroup) []*RebateBatch {
	out := []*RebateBatch{}
	for _, item := range items {
		derived := NewRebateBatch(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectRebateBatch(item *RebateBatch) string {
	return onboardingestimate.NormalizeOnboardingBundleCode(item.Code)
}
