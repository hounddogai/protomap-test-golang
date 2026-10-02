package audit

import (
	commissionthreshold "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/threshold"
)

func SummarizeCommissionThresholdsForScore(items []*commissionthreshold.CommissionThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDefaultCommissionScoresFromThreshold(items []*commissionthreshold.CommissionThreshold) []*DefaultCommissionScore {
	out := []*DefaultCommissionScore{}
	for _, item := range items {
		derived := NewDefaultCommissionScore(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanDefaultCommissionScore(item *DefaultCommissionScore) string {
	return commissionthreshold.NormalizeCommissionMilestoneCode(item.Code)
}
