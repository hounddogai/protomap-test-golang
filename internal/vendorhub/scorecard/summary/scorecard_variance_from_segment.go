package summary

import (
	scorecardslot "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/slot"
)

func SummarizeBatchedScorecardSegmentsForVariance(items []*scorecardslot.BatchedScorecardSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveScorecardVariancesFromSegment(items []*scorecardslot.BatchedScorecardSegment) []*ScorecardVariance {
	out := []*ScorecardVariance{}
	for _, item := range items {
		derived := NewScorecardVariance(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceScorecardVariance(item *ScorecardVariance) string {
	return scorecardslot.PrimaryScorecardMilestoneBucket(item.NetVolume())
}
