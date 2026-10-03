package tier

import (
	endlessaisleforecast "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/forecast"
)

func SummarizeEndlessAisleMappingsForQuota(items []*endlessaisleforecast.EndlessAisleMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveClickReserveQuotasFromMapping(items []*endlessaisleforecast.EndlessAisleMapping) []*ClickReserveQuota {
	out := []*ClickReserveQuota{}
	for _, item := range items {
		derived := NewClickReserveQuota(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanClickReserveQuota(item *ClickReserveQuota) float64 {
	return endlessaisleforecast.EndlessAisleForecastWeight(7, true)
}
