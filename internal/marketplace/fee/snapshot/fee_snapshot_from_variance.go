package snapshot

import (
	listingqualityaudit "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/audit"
)

func SummarizeListingQualityVariancesForSnapshot(items []*listingqualityaudit.ListingQualityVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveFeeSnapshotsFromVariance(items []*listingqualityaudit.ListingQualityVariance) []*FeeSnapshot {
	out := []*FeeSnapshot{}
	for _, item := range items {
		derived := NewFeeSnapshot(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeFeeSnapshot(item *FeeSnapshot) float64 {
	return listingqualityaudit.ListingQualityAuditWeight(2, true)
}
