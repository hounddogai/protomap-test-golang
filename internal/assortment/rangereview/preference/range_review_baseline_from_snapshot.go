package preference

import (
	facingestimate "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/estimate"
)

func SummarizeFacingSnapshotsForBaseline(items []*facingestimate.FacingSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveRangeReviewBaselinesFromSnapshot(items []*facingestimate.FacingSnapshot) []*RangeReviewBaseline {
	out := []*RangeReviewBaseline{}
	for _, item := range items {
		derived := NewRangeReviewBaseline(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignRangeReviewBaseline(item *RangeReviewBaseline) float64 {
	return facingestimate.FacingEstimateWeight(9, true)
}
