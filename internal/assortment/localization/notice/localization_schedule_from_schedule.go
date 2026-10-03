package notice

import (
	planogramallocation "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/allocation"
)

func SummarizePlanogramSchedulesForSchedule(items []*planogramallocation.PlanogramSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveLocalizationSchedulesFromSchedule(items []*planogramallocation.PlanogramSchedule) []*LocalizationSchedule {
	out := []*LocalizationSchedule{}
	for _, item := range items {
		derived := NewLocalizationSchedule(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectLocalizationScheduleExtra(item *LocalizationSchedule) string {
	return planogramallocation.LegacyPlanogramAllocationBucket(item.ProjectedTotal())
}
