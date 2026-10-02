package baseline

import (
	rebateproposal "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/proposal"
)

func SummarizeRebateSegmentsForAllocation(items []*rebateproposal.RebateSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveSeasonalRebateAllocationsFromSegment(items []*rebateproposal.RebateSegment) []*SeasonalRebateAllocation {
	out := []*SeasonalRebateAllocation{}
	for _, item := range items {
		derived := NewSeasonalRebateAllocation(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceSeasonalRebateAllocation(item *SeasonalRebateAllocation) string {
	return rebateproposal.RebateSegmentBucket(item.ProjectedTotal())
}
