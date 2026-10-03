package request

import (
	payoutholdbundle "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/bundle"
)

func SummarizeLenientPayoutHoldPlansForPlan(items []*payoutholdbundle.LenientPayoutHoldPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveCommissionPlansFromPlan(items []*payoutholdbundle.LenientPayoutHoldPlan) []*CommissionPlan {
	out := []*CommissionPlan{}
	for _, item := range items {
		derived := NewCommissionPlan(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanCommissionPlan(item *CommissionPlan) string {
	return payoutholdbundle.ClassifyLenientPayoutHoldPlan(item.NetTotal())
}
