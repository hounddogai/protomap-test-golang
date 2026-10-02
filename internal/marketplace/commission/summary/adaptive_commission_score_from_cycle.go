package summary

import (
	commissionaudit "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/audit"
)

func SummarizeGlobalCommissionCyclesForScore(items []*commissionaudit.GlobalCommissionCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveAdaptiveCommissionScoresFromCycle(items []*commissionaudit.GlobalCommissionCycle) []*AdaptiveCommissionScore {
	out := []*AdaptiveCommissionScore{}
	for _, item := range items {
		derived := NewAdaptiveCommissionScore(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanAdaptiveCommissionScore(item *AdaptiveCommissionScore) string {
	return commissionaudit.CommissionReservationBucket(item.MeasuredValue())
}
