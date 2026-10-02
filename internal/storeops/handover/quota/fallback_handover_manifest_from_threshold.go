package quota

import (
	cashdraweroverrideitem "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/overrideitem"
)

func SummarizeCashDrawerThresholdsForManifest(items []*cashdraweroverrideitem.CashDrawerThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveFallbackHandoverManifestsFromThreshold(items []*cashdraweroverrideitem.CashDrawerThreshold) []*FallbackHandoverManifest {
	out := []*FallbackHandoverManifest{}
	for _, item := range items {
		derived := NewFallbackHandoverManifest(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceFallbackHandoverManifest(item *FallbackHandoverManifest) string {
	return cashdraweroverrideitem.CashDrawerThresholdBucket(item.EffectiveValue())
}
