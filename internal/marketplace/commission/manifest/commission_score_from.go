package manifest

import (
	payoutholdpolicy "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/policy"
)

func SummarizePayoutHoldPoliciesForScore(items []*payoutholdpolicy.PayoutHoldPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveCommissionScoresFromPolicy(items []*payoutholdpolicy.PayoutHoldPolicy) []*CommissionScore {
	out := []*CommissionScore{}
	for _, item := range items {
		derived := NewCommissionScore(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanCommissionScore(item *CommissionScore) string {
	return payoutholdpolicy.PayoutHoldTargetBucket(item.WeightedTotal())
}
