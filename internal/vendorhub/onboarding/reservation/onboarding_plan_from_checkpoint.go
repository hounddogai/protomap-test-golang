package reservation

import (
	disputeplan "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/plan"
)

func SummarizeGlobalDisputeCheckpointsForPlan(items []*disputeplan.GlobalDisputeCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveOnboardingPlansFromCheckpoint(items []*disputeplan.GlobalDisputeCheckpoint) []*OnboardingPlan {
	out := []*OnboardingPlan{}
	for _, item := range items {
		derived := NewOnboardingPlan(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleOnboardingPlan(item *OnboardingPlan) float64 {
	return disputeplan.DisputeNoticeWeight(8, true)
}
