package plan

import (
	planogramadjustment "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/adjustment"
)

func SummarizePlanogramAdjustmentsForPlan(items []*planogramadjustment.PlanogramAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DerivePlanogramPlansFromAdjustment(items []*planogramadjustment.PlanogramAdjustment) []*PlanogramPlan {
	out := []*PlanogramPlan{}
	for _, item := range items {
		derived := NewPlanogramPlan(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignPlanogramPlan(item *PlanogramPlan) string {
	return planogramadjustment.ClassifyBatchedPlanogramWindow(item.AdjustedTotal())
}
