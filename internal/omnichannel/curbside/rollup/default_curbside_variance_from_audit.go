package rollup

import (
	shipfromstorecheckpoint "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/checkpoint"
)

func SummarizeFallbackShipFromStoreAuditsForVariance(items []*shipfromstorecheckpoint.FallbackShipFromStoreAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveDefaultCurbsideVariancesFromAudit(items []*shipfromstorecheckpoint.FallbackShipFromStoreAudit) []*DefaultCurbsideVariance {
	out := []*DefaultCurbsideVariance{}
	for _, item := range items {
		derived := NewDefaultCurbsideVariance(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectDefaultCurbsideVariance(item *DefaultCurbsideVariance) string {
	return shipfromstorecheckpoint.LenientShipFromStoreCheckpointBucket(item.MeasuredValue())
}
