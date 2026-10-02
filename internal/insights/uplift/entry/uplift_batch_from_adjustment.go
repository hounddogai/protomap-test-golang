package entry

import (
	cohortcohortadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/cohortadjustment"
)

func SummarizeDefaultCohortAdjustmentsForBatch(items []*cohortcohortadjustment.DefaultCohortAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveUpliftBatchesFromAdjustment(items []*cohortcohortadjustment.DefaultCohortAdjustment) []*UpliftBatch {
	out := []*UpliftBatch{}
	for _, item := range items {
		derived := NewUpliftBatch(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleUpliftBatch(item *UpliftBatch) string {
	return cohortcohortadjustment.ClassifyDefaultCohortAdjustment(item.ProjectedTotal())
}
