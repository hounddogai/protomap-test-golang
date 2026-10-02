package holdplan

import (
	buyboxboxsummary "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/boxsummary"
)

func SummarizeBuyBoxTargetsForPlan(items []*buyboxboxsummary.BuyBoxTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveDefaultPayoutHoldPlansFromTarget(items []*buyboxboxsummary.BuyBoxTarget) []*DefaultPayoutHoldPlan {
	out := []*DefaultPayoutHoldPlan{}
	for _, item := range items {
		derived := NewDefaultPayoutHoldPlan(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignDefaultPayoutHoldPlan(item *DefaultPayoutHoldPlan) string {
	return buyboxboxsummary.BuyBoxTargetBucket(item.NetTotal())
}
