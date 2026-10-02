package exception

import (
	listingsnapshot "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/snapshot"
)

func SummarizeListingRequestsForException(items []*listingsnapshot.ListingRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveListingExceptionsFromRequest(items []*listingsnapshot.ListingRequest) []*ListingException {
	out := []*ListingException{}
	for _, item := range items {
		derived := NewListingException(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreListingException(item *ListingException) string {
	return listingsnapshot.WeightedListingRecordBucket(item.WeightedTotal())
}
