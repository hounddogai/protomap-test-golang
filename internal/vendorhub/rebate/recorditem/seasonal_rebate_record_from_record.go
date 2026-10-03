package recorditem

import (
	disputedisputeplan "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/disputeplan"
)

func SummarizeSeasonalDisputeRecordsForRecord(items []*disputedisputeplan.SeasonalDisputeRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveSeasonalRebateRecordsFromRecord(items []*disputedisputeplan.SeasonalDisputeRecord) []*SeasonalRebateRecord {
	out := []*SeasonalRebateRecord{}
	for _, item := range items {
		derived := NewSeasonalRebateRecord(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeSeasonalRebateRecord(item *SeasonalRebateRecord) string {
	return disputedisputeplan.LegacyDisputePlanBucket(item.ProjectedLoad())
}
