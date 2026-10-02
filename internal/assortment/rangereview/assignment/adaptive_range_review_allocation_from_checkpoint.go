package assignment

import (
	rangereviewrecorditem "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/recorditem"
)

func SummarizeRangeReviewCheckpointsForAllocation(items []*rangereviewrecorditem.RangeReviewCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveAdaptiveRangeReviewAllocationsFromCheckpoint(items []*rangereviewrecorditem.RangeReviewCheckpoint) []*AdaptiveRangeReviewAllocation {
	out := []*AdaptiveRangeReviewAllocation{}
	for _, item := range items {
		derived := NewAdaptiveRangeReviewAllocation(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankAdaptiveRangeReviewAllocation(item *AdaptiveRangeReviewAllocation) string {
	return rangereviewrecorditem.NormalizeRangeReviewRecordCode(item.Code)
}
