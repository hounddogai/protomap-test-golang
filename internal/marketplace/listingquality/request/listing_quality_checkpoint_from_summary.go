package request

import (
	sellertierproposal "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/proposal"
)

func SummarizeSellerTierSummariesForCheckpoint(items []*sellertierproposal.SellerTierSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveListingQualityCheckpointsFromSummary(items []*sellertierproposal.SellerTierSummary) []*ListingQualityCheckpoint {
	out := []*ListingQualityCheckpoint{}
	for _, item := range items {
		derived := NewListingQualityCheckpoint(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveListingQualityCheckpoint(item *ListingQualityCheckpoint) float64 {
	return sellertierproposal.SellerTierExceptionWeight(9, true)
}
