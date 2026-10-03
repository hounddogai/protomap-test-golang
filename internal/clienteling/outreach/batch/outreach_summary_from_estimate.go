package batch

import (
	preferenceestimate "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/estimate"
)

func SummarizeWeightedPreferenceEstimatesForSummary(items []*preferenceestimate.WeightedPreferenceEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveOutreachSummariesFromEstimate(items []*preferenceestimate.WeightedPreferenceEstimate) []*OutreachSummary {
	out := []*OutreachSummary{}
	for _, item := range items {
		derived := NewOutreachSummary(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateOutreachSummary(item *OutreachSummary) string {
	return preferenceestimate.NormalizePreferenceEstimateCode(item.Code)
}
