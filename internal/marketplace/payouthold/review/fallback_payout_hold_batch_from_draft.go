package review

import (
	listingqualitypreference "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/preference"
)

func SummarizeListingQualityDraftsForBatch(items []*listingqualitypreference.ListingQualityDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveFallbackPayoutHoldBatchesFromDraft(items []*listingqualitypreference.ListingQualityDraft) []*FallbackPayoutHoldBatch {
	out := []*FallbackPayoutHoldBatch{}
	for _, item := range items {
		derived := NewFallbackPayoutHoldBatch(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateFallbackPayoutHoldBatch(item *FallbackPayoutHoldBatch) string {
	return listingqualitypreference.ClassifyListingQualityPreference(item.WeightedLoad())
}
