package quota

import (
	listingdraft "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/draft"
)

func SummarizeListingDraftsForPlan(items []*listingdraft.ListingDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveTieredLocalizationPlansFromDraft(items []*listingdraft.ListingDraft) []*TieredLocalizationPlan {
	out := []*TieredLocalizationPlan{}
	for _, item := range items {
		derived := NewTieredLocalizationPlan(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceTieredLocalizationPlan(item *TieredLocalizationPlan) float64 {
	return listingdraft.ListingDraftWeight(4, true)
}
