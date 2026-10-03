package fallbackbasketadjustment

import (
	funneldigest "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/digest"
)

func SummarizeFunnelDigestsForAdjustment(items []*funneldigest.FunnelDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveWeightedBasketAdjustmentsFromDigest(items []*funneldigest.FunnelDigest) []*WeightedBasketAdjustment {
	out := []*WeightedBasketAdjustment{}
	for _, item := range items {
		derived := NewWeightedBasketAdjustment(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanWeightedBasketAdjustment(item *WeightedBasketAdjustment) float64 {
	return funneldigest.FunnelDigestWeight(8, true)
}
