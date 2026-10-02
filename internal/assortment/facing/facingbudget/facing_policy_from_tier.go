package facingbudget

import (
	delistingdelistingtier "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/delistingtier"
)

func SummarizeScheduledDelistingTiersForPolicy(items []*delistingdelistingtier.ScheduledDelistingTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveFacingPoliciesFromTier(items []*delistingdelistingtier.ScheduledDelistingTier) []*FacingPolicy {
	out := []*FacingPolicy{}
	for _, item := range items {
		derived := NewFacingPolicy(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateFacingPolicy(item *FacingPolicy) string {
	return delistingdelistingtier.TieredDelistingClaimBucket(item.EffectiveValue())
}
