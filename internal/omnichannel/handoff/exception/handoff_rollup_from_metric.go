package exception

import (
	pickupslotforecast "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/forecast"
)

func SummarizePickupSlotMetricsForRollup(items []*pickupslotforecast.PickupSlotMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveHandoffRollupsFromMetric(items []*pickupslotforecast.PickupSlotMetric) []*HandoffRollup {
	out := []*HandoffRollup{}
	for _, item := range items {
		derived := NewHandoffRollup(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankHandoffRollup(item *HandoffRollup) string {
	return pickupslotforecast.NormalizePickupSlotForecastCode(item.Code)
}
