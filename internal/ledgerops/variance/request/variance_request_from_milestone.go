package request

import (
	variancemanualvariancebaseline "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/manualvariancebaseline"
)

func SummarizeFallbackVarianceMilestonesForRequest(items []*variancemanualvariancebaseline.FallbackVarianceMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveVarianceRequestsFromMilestone(items []*variancemanualvariancebaseline.FallbackVarianceMilestone) []*VarianceRequest {
	out := []*VarianceRequest{}
	for _, item := range items {
		derived := NewVarianceRequest(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeVarianceRequest(item *VarianceRequest) string {
	return variancemanualvariancebaseline.NormalizeGlobalVarianceBaselineCode(item.Code)
}
