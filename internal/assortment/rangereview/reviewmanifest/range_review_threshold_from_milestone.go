package reviewmanifest

import (
	facingtemplate "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/template"
)

func SummarizeFacingMilestonesForThreshold(items []*facingtemplate.FacingMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveRangeReviewThresholdsFromMilestone(items []*facingtemplate.FacingMilestone) []*RangeReviewThreshold {
	out := []*RangeReviewThreshold{}
	for _, item := range items {
		derived := NewRangeReviewThreshold(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleRangeReviewThreshold(item *RangeReviewThreshold) string {
	return facingtemplate.FacingMilestoneBucket(item.EffectiveVolume())
}
