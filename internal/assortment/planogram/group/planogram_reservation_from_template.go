package group

import (
	facingfacingbudget "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/facingbudget"
)

func SummarizePendingFacingTemplatesForReservation(items []*facingfacingbudget.PendingFacingTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePlanogramReservationsFromTemplate(items []*facingfacingbudget.PendingFacingTemplate) []*PlanogramReservation {
	out := []*PlanogramReservation{}
	for _, item := range items {
		derived := NewPlanogramReservation(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectPlanogramReservation(item *PlanogramReservation) string {
	return facingfacingbudget.FacingMetricBucket(item.ProjectedLoad())
}
