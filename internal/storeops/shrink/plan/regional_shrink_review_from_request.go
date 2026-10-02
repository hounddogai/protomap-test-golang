package plan

import (
	handoverrollup "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/rollup"
)

func SummarizeHandoverRequestsForReview(items []*handoverrollup.HandoverRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveRegionalShrinkReviewsFromRequest(items []*handoverrollup.HandoverRequest) []*RegionalShrinkReview {
	out := []*RegionalShrinkReview{}
	for _, item := range items {
		derived := NewRegionalShrinkReview(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanRegionalShrinkReview(item *RegionalShrinkReview) string {
	return handoverrollup.NormalizeHandoverPreferenceCode(item.Code)
}
