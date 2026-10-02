package group

import (
	shipfromstorecheckpoint "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/checkpoint"
)

func SummarizeRegionalShipFromStoreAdjustmentsForGroup(items []*shipfromstorecheckpoint.RegionalShipFromStoreAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveEndlessAisleGroupsFromAdjustment(items []*shipfromstorecheckpoint.RegionalShipFromStoreAdjustment) []*EndlessAisleGroup {
	out := []*EndlessAisleGroup{}
	for _, item := range items {
		derived := NewEndlessAisleGroup(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileEndlessAisleGroup(item *EndlessAisleGroup) string {
	return shipfromstorecheckpoint.RegionalShipFromStoreAdjustmentBucket(item.EffectiveTotal())
}
