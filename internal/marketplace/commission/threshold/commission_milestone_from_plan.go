package threshold

import (
	payoutholdplan "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/plan"
)

func SummarizePayoutHoldPlansForMilestone(items []*payoutholdplan.PayoutHoldPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveCommissionMilestonesFromPlan(items []*payoutholdplan.PayoutHoldPlan) []*CommissionMilestone {
	out := []*CommissionMilestone{}
	for _, item := range items {
		derived := NewCommissionMilestone(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeCommissionMilestone(item *CommissionMilestone) string {
	return payoutholdplan.PayoutHoldTierBucket(item.EffectiveLoad())
}
