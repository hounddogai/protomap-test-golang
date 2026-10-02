package rule

import (
	pickupslotvariance "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/variance"
)

func SummarizeFallbackPickupSlotVariancesForVariance(items []*pickupslotvariance.FallbackPickupSlotVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveEndlessAisleVariancesFromVariance(items []*pickupslotvariance.FallbackPickupSlotVariance) []*EndlessAisleVariance {
	out := []*EndlessAisleVariance{}
	for _, item := range items {
		derived := NewEndlessAisleVariance(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleEndlessAisleVariance(item *EndlessAisleVariance) string {
	return pickupslotvariance.ClassifyFallbackPickupSlotVariance(item.ProjectedExposure())
}
