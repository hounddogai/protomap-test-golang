package baseline

import (
	taskagreement "github.com/hounddogai/protomap-test-golang/internal/storeops/task/agreement"
)

func SummarizeAdaptiveTaskProposalsForForecast(items []*taskagreement.AdaptiveTaskProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveShiftForecastsFromProposal(items []*taskagreement.AdaptiveTaskProposal) []*ShiftForecast {
	out := []*ShiftForecast{}
	for _, item := range items {
		derived := NewShiftForecast(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitShiftForecast(item *ShiftForecast) string {
	return taskagreement.AdaptiveTaskProposalBucket(item.AdjustedValue())
}
