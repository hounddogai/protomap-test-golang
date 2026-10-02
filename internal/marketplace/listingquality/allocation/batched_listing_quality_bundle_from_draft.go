package allocation

import (
	listingqualityqualityrollup "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/qualityrollup"
)

func SummarizeCappedListingQualityDraftsForBundle(items []*listingqualityqualityrollup.CappedListingQualityDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveBatchedListingQualityBundlesFromDraft(items []*listingqualityqualityrollup.CappedListingQualityDraft) []*BatchedListingQualityBundle {
	out := []*BatchedListingQualityBundle{}
	for _, item := range items {
		derived := NewBatchedListingQualityBundle(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignBatchedListingQualityBundle(item *BatchedListingQualityBundle) string {
	return listingqualityqualityrollup.NormalizeRollingListingQualityRollupCode(item.Code)
}
