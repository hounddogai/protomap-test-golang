package entry

import (
	listingqualitybudget "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/budget"
)

func SummarizeListingQualityBudgetsForEntry(items []*listingqualitybudget.ListingQualityBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveSellerTierEntriesFromBudget(items []*listingqualitybudget.ListingQualityBudget) []*SellerTierEntry {
	out := []*SellerTierEntry{}
	for _, item := range items {
		derived := NewSellerTierEntry(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankSellerTierEntry(item *SellerTierEntry) string {
	return listingqualitybudget.NormalizeListingQualityBudgetCode(item.Code)
}
