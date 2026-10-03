package target

import (
	cashdrawerallocation "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/allocation"
)

func SummarizeLegacyCashDrawerSchedulesForRequest(items []*cashdrawerallocation.LegacyCashDrawerSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCappedMarkdownRequestsFromSchedule(items []*cashdrawerallocation.LegacyCashDrawerSchedule) []*CappedMarkdownRequest {
	out := []*CappedMarkdownRequest{}
	for _, item := range items {
		derived := NewCappedMarkdownRequest(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleCappedMarkdownRequest(item *CappedMarkdownRequest) string {
	return cashdrawerallocation.NormalizeLegacyCashDrawerScheduleCode(item.Code)
}
