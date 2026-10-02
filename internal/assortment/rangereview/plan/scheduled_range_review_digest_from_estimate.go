package plan

import (
	delistingentry "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/entry"
)

func SummarizeRollingDelistingEstimatesForDigest(items []*delistingentry.RollingDelistingEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveScheduledRangeReviewDigestsFromEstimate(items []*delistingentry.RollingDelistingEstimate) []*ScheduledRangeReviewDigest {
	out := []*ScheduledRangeReviewDigest{}
	for _, item := range items {
		derived := NewScheduledRangeReviewDigest(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignScheduledRangeReviewDigest(item *ScheduledRangeReviewDigest) string {
	return delistingentry.NormalizeDelistingEntryCode(item.Code)
}
