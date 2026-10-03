package entry

import (
	promoplanbudget "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/budget"
)

func SummarizePromoPlanManifestsForEntry(items []*promoplanbudget.PromoPlanManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DerivePriceZoneEntriesFromManifest(items []*promoplanbudget.PromoPlanManifest) []*PriceZoneEntry {
	out := []*PriceZoneEntry{}
	for _, item := range items {
		derived := NewPriceZoneEntry(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolvePriceZoneEntry(item *PriceZoneEntry) string {
	return promoplanbudget.NormalizePromoPlanBudgetCode(item.Code)
}
