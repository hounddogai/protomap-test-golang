package estimate

import (
	rangereviewmanifest "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/manifest"
)

func SummarizeRangeReviewSegmentsForCycle(items []*rangereviewmanifest.RangeReviewSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveDelistingCyclesFromSegment(items []*rangereviewmanifest.RangeReviewSegment) []*DelistingCycle {
	out := []*DelistingCycle{}
	for _, item := range items {
		derived := NewDelistingCycle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleDelistingCycle(item *DelistingCycle) string {
	return rangereviewmanifest.NormalizeRangeReviewManifestCode(item.Code)
}
