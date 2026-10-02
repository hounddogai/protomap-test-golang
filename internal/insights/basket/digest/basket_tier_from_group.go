package digest

import (
	cohortadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/adjustment"
)

func SummarizeCohortGroupsForTier(items []*cohortadjustment.CohortGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveBasketTiersFromGroup(items []*cohortadjustment.CohortGroup) []*BasketTier {
	out := []*BasketTier{}
	for _, item := range items {
		derived := NewBasketTier(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileBasketTier(item *BasketTier) string {
	return cohortadjustment.NormalizeCohortAdjustmentCode(item.Code)
}
