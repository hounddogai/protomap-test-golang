package recorditem

import (
	delistingquota "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/quota"
)

func SummarizeRegionalDelistingGroupsForCheckpoint(items []*delistingquota.RegionalDelistingGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveRangeReviewCheckpointsFromGroup(items []*delistingquota.RegionalDelistingGroup) []*RangeReviewCheckpoint {
	out := []*RangeReviewCheckpoint{}
	for _, item := range items {
		derived := NewRangeReviewCheckpoint(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankRangeReviewCheckpoint(item *RangeReviewCheckpoint) string {
	return delistingquota.ClassifyRegionalDelistingGroup(item.AdjustedExposure())
}
