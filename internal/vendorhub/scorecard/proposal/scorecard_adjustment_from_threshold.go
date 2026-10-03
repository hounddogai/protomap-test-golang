package proposal

import (
	disputethreshold "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/threshold"
)

func SummarizeDisputeThresholdsForAdjustment(items []*disputethreshold.DisputeThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveScorecardAdjustmentsFromThreshold(items []*disputethreshold.DisputeThreshold) []*ScorecardAdjustment {
	out := []*ScorecardAdjustment{}
	for _, item := range items {
		derived := NewScorecardAdjustment(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectScorecardAdjustment(item *ScorecardAdjustment) string {
	return disputethreshold.NormalizeGlobalDisputeOverrideCode(item.Code)
}
