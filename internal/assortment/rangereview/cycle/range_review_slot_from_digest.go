package cycle

import (
	planogramdigest "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/digest"
)

func SummarizeCappedPlanogramDigestsForSlot(items []*planogramdigest.CappedPlanogramDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveRangeReviewSlotsFromDigest(items []*planogramdigest.CappedPlanogramDigest) []*RangeReviewSlot {
	out := []*RangeReviewSlot{}
	for _, item := range items {
		derived := NewRangeReviewSlot(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchRangeReviewSlot(item *RangeReviewSlot) string {
	return planogramdigest.LegacyPlanogramAgreementBucket(item.WeightedLoad())
}
