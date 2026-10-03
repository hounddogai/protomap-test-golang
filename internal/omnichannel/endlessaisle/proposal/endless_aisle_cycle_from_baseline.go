package proposal

import (
	shipfromstoremetric "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/metric"
)

func SummarizeBatchedShipFromStoreBaselinesForCycle(items []*shipfromstoremetric.BatchedShipFromStoreBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveEndlessAisleCyclesFromBaseline(items []*shipfromstoremetric.BatchedShipFromStoreBaseline) []*EndlessAisleCycle {
	out := []*EndlessAisleCycle{}
	for _, item := range items {
		derived := NewEndlessAisleCycle(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveEndlessAisleCycle(item *EndlessAisleCycle) string {
	return shipfromstoremetric.ClassifyShipFromStoreMetric(item.EffectiveValue())
}
