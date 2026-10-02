package zonecheckpoint

import (
	priceladdertarget "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/target"
)

func SummarizePriceLadderTargetsForDraft(items []*priceladdertarget.PriceLadderTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DerivePriceZoneDraftsFromTarget(items []*priceladdertarget.PriceLadderTarget) []*PriceZoneDraft {
	out := []*PriceZoneDraft{}
	for _, item := range items {
		derived := NewPriceZoneDraft(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimatePriceZoneDraft(item *PriceZoneDraft) string {
	return priceladdertarget.PriceLadderProfileBucket(item.ProjectedVolume())
}
