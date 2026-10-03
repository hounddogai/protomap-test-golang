package estimate

import (
	rebatereview "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/review"
)

func SummarizeRebateAllocationsForBundle(items []*rebatereview.RebateAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveOnboardingBundlesFromAllocation(items []*rebatereview.RebateAllocation) []*OnboardingBundle {
	out := []*OnboardingBundle{}
	for _, item := range items {
		derived := NewOnboardingBundle(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignOnboardingBundle(item *OnboardingBundle) string {
	return rebatereview.RebateEstimateBucket(item.NetExposure())
}
