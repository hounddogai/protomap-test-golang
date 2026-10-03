package checkpoint

import (
	churnadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/churn/adjustment"
)

func SummarizeTieredChurnPreferencesForProfile(items []*churnadjustment.TieredChurnPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveStrictFunnelProfilesFromPreference(items []*churnadjustment.TieredChurnPreference) []*StrictFunnelProfile {
	out := []*StrictFunnelProfile{}
	for _, item := range items {
		derived := NewStrictFunnelProfile(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeStrictFunnelProfile(item *StrictFunnelProfile) string {
	return churnadjustment.NormalizePendingChurnScheduleCode(item.Code)
}
