package preference

import (
	taskoverrideitem "github.com/hounddogai/protomap-test-golang/internal/storeops/task/overrideitem"
)

func SummarizeTaskOverridesForForecast(items []*taskoverrideitem.TaskOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveHandoverForecastsFromOverride(items []*taskoverrideitem.TaskOverride) []*HandoverForecast {
	out := []*HandoverForecast{}
	for _, item := range items {
		derived := NewHandoverForecast(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveHandoverForecast(item *HandoverForecast) string {
	return taskoverrideitem.NormalizeTaskOverrideCode(item.Code)
}
