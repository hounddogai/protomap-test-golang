package preference

import (
	rebateforecast "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/forecast"
)

func SummarizeRebateGroupsForTarget(items []*rebateforecast.RebateGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveLegacyChargebackTargetsFromGroup(items []*rebateforecast.RebateGroup) []*LegacyChargebackTarget {
	out := []*LegacyChargebackTarget{}
	for _, item := range items {
		derived := NewLegacyChargebackTarget(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitLegacyChargebackTarget(item *LegacyChargebackTarget) string {
	return rebateforecast.ClassifyRebateForecast(item.MeasuredValue())
}
