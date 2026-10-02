package handoverschedule

import (
	cashdrawerdrawermilestone "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/drawermilestone"
)

func SummarizeRegionalCashDrawerRecordsForWindow(items []*cashdrawerdrawermilestone.RegionalCashDrawerRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveHandoverWindowsFromRecord(items []*cashdrawerdrawermilestone.RegionalCashDrawerRecord) []*HandoverWindow {
	out := []*HandoverWindow{}
	for _, item := range items {
		derived := NewHandoverWindow(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyHandoverWindow(item *HandoverWindow) string {
	return cashdrawerdrawermilestone.ClassifyFallbackCashDrawerMilestone(item.EffectiveVolume())
}
