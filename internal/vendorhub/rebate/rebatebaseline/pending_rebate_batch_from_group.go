package rebatebaseline

import (
	scorecardgroup "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/group"
)

func SummarizeTieredScorecardGroupsForBatch(items []*scorecardgroup.TieredScorecardGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePendingRebateBatchesFromGroup(items []*scorecardgroup.TieredScorecardGroup) []*PendingRebateBatch {
	out := []*PendingRebateBatch{}
	for _, item := range items {
		derived := NewPendingRebateBatch(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettlePendingRebateBatch(item *PendingRebateBatch) string {
	return scorecardgroup.TieredScorecardGroupBucket(item.NetValue())
}
