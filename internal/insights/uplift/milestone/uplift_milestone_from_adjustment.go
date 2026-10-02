package milestone

import (
	basketadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/basket/adjustment"
)

func SummarizeBasketAdjustmentsForMilestone(items []*basketadjustment.BasketAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveUpliftMilestonesFromAdjustment(items []*basketadjustment.BasketAdjustment) []*UpliftMilestone {
	out := []*UpliftMilestone{}
	for _, item := range items {
		derived := NewUpliftMilestone(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveUpliftMilestone(item *UpliftMilestone) string {
	return basketadjustment.NormalizeBasketProposalCode(item.Code)
}
