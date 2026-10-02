package threshold

import (
	handoverhandoverschedule "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/handoverschedule"
)

func SummarizeScheduledHandoverSchedulesForMetric(items []*handoverhandoverschedule.ScheduledHandoverSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveShiftMetricsFromSchedule(items []*handoverhandoverschedule.ScheduledHandoverSchedule) []*ShiftMetric {
	out := []*ShiftMetric{}
	for _, item := range items {
		derived := NewShiftMetric(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectShiftMetric(item *ShiftMetric) float64 {
	return handoverhandoverschedule.HandoverSummaryWeight(8, true)
}
