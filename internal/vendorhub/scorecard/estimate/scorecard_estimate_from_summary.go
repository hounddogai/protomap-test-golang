package estimate

import (
	disputedisputesummary "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/disputesummary"
)

func SummarizeLegacyDisputeSummariesForEstimate(items []*disputedisputesummary.LegacyDisputeSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveScorecardEstimatesFromSummary(items []*disputedisputesummary.LegacyDisputeSummary) []*ScorecardEstimate {
	out := []*ScorecardEstimate{}
	for _, item := range items {
		derived := NewScorecardEstimate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankScorecardEstimate(item *ScorecardEstimate) string {
	return disputedisputesummary.LegacyDisputeSummaryBucket(item.NetExposure())
}
