package plan

import (
	endlessaisleslot "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/slot"
)

func SummarizeEndlessAisleRollupsForTemplate(items []*endlessaisleslot.EndlessAisleRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveShipFromStoreTemplatesFromRollup(items []*endlessaisleslot.EndlessAisleRollup) []*ShipFromStoreTemplate {
	out := []*ShipFromStoreTemplate{}
	for _, item := range items {
		derived := NewShipFromStoreTemplate(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeShipFromStoreTemplate(item *ShipFromStoreTemplate) string {
	return endlessaisleslot.EndlessAisleRollupBucket(item.EffectiveTotal())
}
