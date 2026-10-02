package group

import (
	planogramdigest "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/digest"
)

func SummarizeCappedPlanogramDigestsForReservation(items []*planogramdigest.CappedPlanogramDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DerivePlanogramReservationsFromDigest(items []*planogramdigest.CappedPlanogramDigest) []*PlanogramReservation {
	out := []*PlanogramReservation{}
	for _, item := range items {
		derived := NewPlanogramReservation(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyPlanogramReservation(item *PlanogramReservation) float64 {
	return planogramdigest.GlobalPlanogramBundleWeight(8, true)
}
