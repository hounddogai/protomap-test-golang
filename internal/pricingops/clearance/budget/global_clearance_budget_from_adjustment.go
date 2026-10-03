package budget

import (
	pricezoneclaim "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/claim"
)

func SummarizeAdaptivePriceZoneAdjustmentsForBudget(items []*pricezoneclaim.AdaptivePriceZoneAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveGlobalClearanceBudgetsFromAdjustment(items []*pricezoneclaim.AdaptivePriceZoneAdjustment) []*GlobalClearanceBudget {
	out := []*GlobalClearanceBudget{}
	for _, item := range items {
		derived := NewGlobalClearanceBudget(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileGlobalClearanceBudget(item *GlobalClearanceBudget) string {
	return pricezoneclaim.PriceZoneSnapshotBucket(item.WeightedExposure())
}
