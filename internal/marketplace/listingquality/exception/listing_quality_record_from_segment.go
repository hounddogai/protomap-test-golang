package exception

import (
	listingqualityentry "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/entry"
)

func SummarizeListingQualitySegmentsForRecord(items []*listingqualityentry.ListingQualitySegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveListingQualityRecordsFromSegment(items []*listingqualityentry.ListingQualitySegment) []*ListingQualityRecord {
	out := []*ListingQualityRecord{}
	for _, item := range items {
		derived := NewListingQualityRecord(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateListingQualityRecord(item *ListingQualityRecord) float64 {
	return listingqualityentry.ListingQualitySegmentWeight(1, true)
}
