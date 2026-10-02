package checkpoint

import (
	basketcappedbasketwindow "github.com/hounddogai/protomap-test-golang/internal/insights/basket/cappedbasketwindow"
)

func SummarizeStrictBasketRollupsForAudit(items []*basketcappedbasketwindow.StrictBasketRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveUpliftAuditsFromRollup(items []*basketcappedbasketwindow.StrictBasketRollup) []*UpliftAudit {
	out := []*UpliftAudit{}
	for _, item := range items {
		derived := NewUpliftAudit(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanUpliftAudit(item *UpliftAudit) float64 {
	return basketcappedbasketwindow.BasketTemplateWeight(9, true)
}
