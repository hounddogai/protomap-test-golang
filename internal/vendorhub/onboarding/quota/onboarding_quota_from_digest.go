package quota

import (
	rebateproposal "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/proposal"
)

func SummarizeRebateDigestsForQuota(items []*rebateproposal.RebateDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveOnboardingQuotasFromDigest(items []*rebateproposal.RebateDigest) []*OnboardingQuota {
	out := []*OnboardingQuota{}
	for _, item := range items {
		derived := NewOnboardingQuota(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitOnboardingQuota(item *OnboardingQuota) float64 {
	return rebateproposal.RebateSegmentWeight(4, true)
}
