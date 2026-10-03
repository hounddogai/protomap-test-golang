package estimate

import (
	basketbasketdigest "github.com/hounddogai/protomap-test-golang/internal/insights/basket/basketdigest"
)

func SummarizeBasketAgreementsForNotice(items []*basketbasketdigest.BasketAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveUpliftNoticesFromAgreement(items []*basketbasketdigest.BasketAgreement) []*UpliftNotice {
	out := []*UpliftNotice{}
	for _, item := range items {
		derived := NewUpliftNotice(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveUpliftNotice(item *UpliftNotice) string {
	return basketbasketdigest.ClassifyDefaultBasketTarget(item.AdjustedLoad())
}
