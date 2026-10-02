package window

import (
	funnelrule "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/rule"
)

func SummarizeGlobalFunnelPlansForWindow(items []*funnelrule.GlobalFunnelPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCohortWindowsFromPlan(items []*funnelrule.GlobalFunnelPlan) []*CohortWindow {
	out := []*CohortWindow{}
	for _, item := range items {
		derived := NewCohortWindow(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchCohortWindow(item *CohortWindow) string {
	return funnelrule.NormalizeAdaptiveFunnelPreferenceCode(item.Code)
}
