package request

import (
	shipfromstoremetric "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/metric"
)

func SummarizeBatchedShipFromStoreBaselinesForWindow(items []*shipfromstoremetric.BatchedShipFromStoreBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveScheduledHandoffWindowsFromBaseline(items []*shipfromstoremetric.BatchedShipFromStoreBaseline) []*ScheduledHandoffWindow {
	out := []*ScheduledHandoffWindow{}
	for _, item := range items {
		derived := NewScheduledHandoffWindow(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignScheduledHandoffWindow(item *ScheduledHandoffWindow) string {
	return shipfromstoremetric.ClassifyShipFromStoreMetric(item.NetExposure())
}
