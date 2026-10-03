package tier

import (
	stylistexception "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/exception"
)

func SummarizeStylistEntriesForSummary(items []*stylistexception.StylistEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveWishlistSummariesFromEntry(items []*stylistexception.StylistEntry) []*WishlistSummary {
	out := []*WishlistSummary{}
	for _, item := range items {
		derived := NewWishlistSummary(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateWishlistSummary(item *WishlistSummary) string {
	return stylistexception.StylistClaimBucket(item.ProjectedValue())
}
