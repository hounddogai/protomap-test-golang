package adjustment

import (
	endlessaislerule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/rule"
)

func SummarizeEndlessAisleVariancesForEstimate(items []*endlessaislerule.EndlessAisleVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveStrictClickReserveEstimatesFromVariance(items []*endlessaislerule.EndlessAisleVariance) []*StrictClickReserveEstimate {
	out := []*StrictClickReserveEstimate{}
	for _, item := range items {
		derived := NewStrictClickReserveEstimate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyStrictClickReserveEstimate(item *StrictClickReserveEstimate) float64 {
	return endlessaislerule.EndlessAisleMilestoneWeight(8, true)
}
