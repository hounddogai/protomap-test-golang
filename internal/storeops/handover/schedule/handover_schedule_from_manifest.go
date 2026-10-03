package schedule

import (
	cashdrawerdrawerschedule "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/drawerschedule"
	shiftbatch "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/batch"
)

func SummarizeDefaultShiftManifestsForSchedule(items []*shiftbatch.DefaultShiftManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveHandoverSchedulesFromManifest(items []*shiftbatch.DefaultShiftManifest) []*HandoverSchedule {
	out := []*HandoverSchedule{}
	for _, item := range items {
		derived := NewHandoverSchedule(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreHandoverSchedule(item *HandoverSchedule) float64 {
	return shiftbatch.ShiftBatchWeight(8, true)
}

func SummarizeRegionalCashDrawerManifestsForSchedule(items []*cashdrawerdrawerschedule.RegionalCashDrawerManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveHandoverSchedulesFromManifestExtra(items []*cashdrawerdrawerschedule.RegionalCashDrawerManifest) []*HandoverSchedule {
	out := []*HandoverSchedule{}
	for _, item := range items {
		derived := NewHandoverSchedule(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitHandoverSchedule(item *HandoverSchedule) string {
	return cashdrawerdrawerschedule.ClassifyCashDrawerTemplate(item.AdjustedValue())
}
