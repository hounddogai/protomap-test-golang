package slot

import (
	shipfromstorecheckpoint "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/checkpoint"
)

func SummarizeFallbackShipFromStoreAuditsForSlot(items []*shipfromstorecheckpoint.FallbackShipFromStoreAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveAdaptiveShipFromStoreSlotsFromAudit(items []*shipfromstorecheckpoint.FallbackShipFromStoreAudit) []*AdaptiveShipFromStoreSlot {
	out := []*AdaptiveShipFromStoreSlot{}
	for _, item := range items {
		derived := NewAdaptiveShipFromStoreSlot(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateAdaptiveShipFromStoreSlot(item *AdaptiveShipFromStoreSlot) string {
	return shipfromstorecheckpoint.FallbackShipFromStoreAgreementBucket(item.WeightedVolume())
}
