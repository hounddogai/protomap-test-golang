package segment

import (
	rebaterebatebaseline "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/rebatebaseline"
)

func SummarizePendingRebateBatchesForSegment(items []*rebaterebatebaseline.PendingRebateBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveScheduledRebateSegmentsFromBatch(items []*rebaterebatebaseline.PendingRebateBatch) []*ScheduledRebateSegment {
	out := []*ScheduledRebateSegment{}
	for _, item := range items {
		derived := NewScheduledRebateSegment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeScheduledRebateSegment(item *ScheduledRebateSegment) string {
	return rebaterebatebaseline.NormalizeLegacyRebateBaselineCode(item.Code)
}
