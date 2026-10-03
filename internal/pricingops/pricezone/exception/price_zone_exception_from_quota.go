package exception

import (
	promoplandigest "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/digest"
)

func SummarizeScheduledPromoPlanQuotasForException(items []*promoplandigest.ScheduledPromoPlanQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DerivePriceZoneExceptionsFromQuota(items []*promoplandigest.ScheduledPromoPlanQuota) []*PriceZoneException {
	out := []*PriceZoneException{}
	for _, item := range items {
		derived := NewPriceZoneException(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanPriceZoneException(item *PriceZoneException) string {
	return promoplandigest.ScheduledPromoPlanQuotaBucket(item.ProjectedExposure())
}
