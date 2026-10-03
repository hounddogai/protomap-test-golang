package review

import (
	remittanceremittanceadjustment "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/remittanceadjustment"
)

func SummarizeRemittanceMilestonesForAdjustment(items []*remittanceremittanceadjustment.RemittanceMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveLegacyVarianceAdjustmentsFromMilestone(items []*remittanceremittanceadjustment.RemittanceMilestone) []*LegacyVarianceAdjustment {
	out := []*LegacyVarianceAdjustment{}
	for _, item := range items {
		derived := NewLegacyVarianceAdjustment(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeLegacyVarianceAdjustment(item *LegacyVarianceAdjustment) string {
	return remittanceremittanceadjustment.ClassifyRemittanceMilestone(item.ProjectedValue())
}
