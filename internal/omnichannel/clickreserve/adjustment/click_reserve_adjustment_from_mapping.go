package adjustment

import (
	clickreservereserverule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/reserverule"
)

func SummarizeClickReserveMappingsForAdjustment(items []*clickreservereserverule.ClickReserveMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveClickReserveAdjustmentsFromMapping(items []*clickreservereserverule.ClickReserveMapping) []*ClickReserveAdjustment {
	out := []*ClickReserveAdjustment{}
	for _, item := range items {
		derived := NewClickReserveAdjustment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchClickReserveAdjustment(item *ClickReserveAdjustment) string {
	return clickreservereserverule.StrictClickReserveRuleBucket(item.AdjustedLoad())
}
