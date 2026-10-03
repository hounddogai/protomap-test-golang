package preference

import (
	sellertierentry "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/entry"
)

func SummarizeSellerTierEntriesForBatch(items []*sellertierentry.SellerTierEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveListingQualityBatchesFromEntry(items []*sellertierentry.SellerTierEntry) []*ListingQualityBatch {
	out := []*ListingQualityBatch{}
	for _, item := range items {
		derived := NewListingQualityBatch(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateListingQualityBatch(item *ListingQualityBatch) string {
	return sellertierentry.NormalizePendingSellerTierWindowCode(item.Code)
}
