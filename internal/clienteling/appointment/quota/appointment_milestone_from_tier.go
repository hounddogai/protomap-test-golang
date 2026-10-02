package quota

import (
	lookbookbudget "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/budget"
)

func SummarizeRegionalLookbookTiersForMilestone(items []*lookbookbudget.RegionalLookbookTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveAppointmentMilestonesFromTier(items []*lookbookbudget.RegionalLookbookTier) []*AppointmentMilestone {
	out := []*AppointmentMilestone{}
	for _, item := range items {
		derived := NewAppointmentMilestone(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankAppointmentMilestone(item *AppointmentMilestone) float64 {
	return lookbookbudget.LookbookBudgetWeight(6, true)
}
