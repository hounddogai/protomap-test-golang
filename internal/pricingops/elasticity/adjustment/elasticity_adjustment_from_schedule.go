package adjustment

import (
	pricezoneexception "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/exception"
)

func SummarizeLenientPriceZoneSchedulesForAdjustment(items []*pricezoneexception.LenientPriceZoneSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveElasticityAdjustmentsFromSchedule(items []*pricezoneexception.LenientPriceZoneSchedule) []*ElasticityAdjustment {
	out := []*ElasticityAdjustment{}
	for _, item := range items {
		derived := NewElasticityAdjustment(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreElasticityAdjustment(item *ElasticityAdjustment) string {
	return pricezoneexception.PriceZoneExceptionBucket(item.ProjectedValue())
}
