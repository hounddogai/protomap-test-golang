package batch

import (
	listinglistingschedule "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/listingschedule"
)

func SummarizeRegionalListingSchedulesForMilestone(items []*listinglistingschedule.RegionalListingSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveBatchedRangeReviewMilestonesFromSchedule(items []*listinglistingschedule.RegionalListingSchedule) []*BatchedRangeReviewMilestone {
	out := []*BatchedRangeReviewMilestone{}
	for _, item := range items {
		derived := NewBatchedRangeReviewMilestone(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeBatchedRangeReviewMilestone(item *BatchedRangeReviewMilestone) string {
	return listinglistingschedule.ClassifyRegionalListingSchedule(item.MeasuredValue())
}
