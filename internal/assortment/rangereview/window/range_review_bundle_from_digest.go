package window

import (
	rangereviewdigest "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/digest"
)

func SummarizeRangeReviewDigestsForBundle(items []*rangereviewdigest.RangeReviewDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveRangeReviewBundlesFromDigest(items []*rangereviewdigest.RangeReviewDigest) []*RangeReviewBundle {
	out := []*RangeReviewBundle{}
	for _, item := range items {
		derived := NewRangeReviewBundle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchRangeReviewBundle(item *RangeReviewBundle) float64 {
	return rangereviewdigest.RangeReviewProfileWeight(2, true)
}
