package baseline

import (
	variancemanualvariancebaseline "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/manualvariancebaseline"
)

func SummarizeFallbackVarianceMilestonesForSegment(items []*variancemanualvariancebaseline.FallbackVarianceMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveTieredReconciliationSegmentsFromMilestone(items []*variancemanualvariancebaseline.FallbackVarianceMilestone) []*TieredReconciliationSegment {
	out := []*TieredReconciliationSegment{}
	for _, item := range items {
		derived := NewTieredReconciliationSegment(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchTieredReconciliationSegment(item *TieredReconciliationSegment) float64 {
	return variancemanualvariancebaseline.FallbackVarianceMilestoneWeight(3, true)
}
