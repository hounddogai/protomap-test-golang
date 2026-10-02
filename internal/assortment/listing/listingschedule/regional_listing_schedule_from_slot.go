package listingschedule

import (
	rangereviewcycle "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/cycle"
)

func SummarizeRangeReviewSlotsForSchedule(items []*rangereviewcycle.RangeReviewSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveRegionalListingSchedulesFromSlot(items []*rangereviewcycle.RangeReviewSlot) []*RegionalListingSchedule {
	out := []*RegionalListingSchedule{}
	for _, item := range items {
		derived := NewRegionalListingSchedule(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchRegionalListingSchedule(item *RegionalListingSchedule) string {
	return rangereviewcycle.ClassifyRangeReviewSlot(item.AdjustedValue())
}
