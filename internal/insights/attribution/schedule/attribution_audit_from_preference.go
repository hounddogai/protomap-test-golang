package schedule

import (
	churnadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/churn/adjustment"
)

func SummarizeTieredChurnPreferencesForAudit(items []*churnadjustment.TieredChurnPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveAttributionAuditsFromPreference(items []*churnadjustment.TieredChurnPreference) []*AttributionAudit {
	out := []*AttributionAudit{}
	for _, item := range items {
		derived := NewAttributionAudit(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveAttributionAudit(item *AttributionAudit) float64 {
	return churnadjustment.ChurnAdjustmentWeight(1, true)
}
