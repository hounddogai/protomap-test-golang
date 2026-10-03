package entry

import (
	listingsegment "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/segment"
)

func SummarizeListingBaselinesForRecord(items []*listingsegment.ListingBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveFacingRecordsFromBaseline(items []*listingsegment.ListingBaseline) []*FacingRecord {
	out := []*FacingRecord{}
	for _, item := range items {
		derived := NewFacingRecord(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveFacingRecord(item *FacingRecord) string {
	return listingsegment.ListingBaselineBucket(item.MeasuredValue())
}
