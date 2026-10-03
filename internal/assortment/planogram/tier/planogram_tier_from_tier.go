package tier

import (
	facingslot "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/slot"
)

func SummarizeFacingTiersForTier(items []*facingslot.FacingTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DerivePlanogramTiersFromTier(items []*facingslot.FacingTier) []*PlanogramTier {
	out := []*PlanogramTier{}
	for _, item := range items {
		derived := NewPlanogramTier(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcilePlanogramTier(item *PlanogramTier) string {
	return facingslot.NormalizeFacingSlotCode(item.Code)
}
