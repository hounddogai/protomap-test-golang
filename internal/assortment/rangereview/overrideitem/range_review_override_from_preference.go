package overrideitem

import (
	rangereviewassignment "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/assignment"
)

func SummarizeRangeReviewPreferencesForOverride(items []*rangereviewassignment.RangeReviewPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRangeReviewOverridesFromPreference(items []*rangereviewassignment.RangeReviewPreference) []*RangeReviewOverride {
	out := []*RangeReviewOverride{}
	for _, item := range items {
		derived := NewRangeReviewOverride(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateRangeReviewOverride(item *RangeReviewOverride) string {
	return rangereviewassignment.LegacyRangeReviewDigestBucket(item.MeasuredValue())
}
