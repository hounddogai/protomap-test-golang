package basketdigest

import (
	basketbasketadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/basket/basketadjustment"
)

func SummarizeBatchedBasketSchedulesForAgreement(items []*basketbasketadjustment.BatchedBasketSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveBasketAgreementsFromSchedule(items []*basketbasketadjustment.BatchedBasketSchedule) []*BasketAgreement {
	out := []*BasketAgreement{}
	for _, item := range items {
		derived := NewBasketAgreement(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchBasketAgreement(item *BasketAgreement) string {
	return basketbasketadjustment.ClassifyGlobalBasketRollup(item.ProjectedTotal())
}
