package qualityrollup

import (
	listingqualitysummary "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/summary"
)

func SummarizeListingQualitySummariesForDraft(items []*listingqualitysummary.ListingQualitySummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveCappedListingQualityDraftsFromSummary(items []*listingqualitysummary.ListingQualitySummary) []*CappedListingQualityDraft {
	out := []*CappedListingQualityDraft{}
	for _, item := range items {
		derived := NewCappedListingQualityDraft(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanCappedListingQualityDraft(item *CappedListingQualityDraft) string {
	return listingqualitysummary.ListingQualitySnapshotBucket(item.ProjectedValue())
}
