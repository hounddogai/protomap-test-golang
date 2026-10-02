package mapping

import (
	journalreview "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/review"
)

func SummarizeJournalMetricsForWindow(items []*journalreview.JournalMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveVarianceWindowsFromMetric(items []*journalreview.JournalMetric) []*VarianceWindow {
	out := []*VarianceWindow{}
	for _, item := range items {
		derived := NewVarianceWindow(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanVarianceWindow(item *VarianceWindow) float64 {
	return journalreview.JournalMetricWeight(3, true)
}
