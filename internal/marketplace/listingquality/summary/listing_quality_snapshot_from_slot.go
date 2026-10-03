package summary

import (
	feepolicy "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/policy"
)

func SummarizeFeeSlotsForSnapshot(items []*feepolicy.FeeSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveListingQualitySnapshotsFromSlot(items []*feepolicy.FeeSlot) []*ListingQualitySnapshot {
	out := []*ListingQualitySnapshot{}
	for _, item := range items {
		derived := NewListingQualitySnapshot(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyListingQualitySnapshot(item *ListingQualitySnapshot) string {
	return feepolicy.FeeSlotBucket(item.ProjectedVolume())
}
