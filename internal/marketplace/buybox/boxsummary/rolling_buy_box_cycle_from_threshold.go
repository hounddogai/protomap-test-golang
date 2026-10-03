package boxsummary

import (
	commissionproposal "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/proposal"
)

func SummarizeGlobalCommissionThresholdsForCycle(items []*commissionproposal.GlobalCommissionThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveRollingBuyBoxCyclesFromThreshold(items []*commissionproposal.GlobalCommissionThreshold) []*RollingBuyBoxCycle {
	out := []*RollingBuyBoxCycle{}
	for _, item := range items {
		derived := NewRollingBuyBoxCycle(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignRollingBuyBoxCycle(item *RollingBuyBoxCycle) string {
	return commissionproposal.NormalizeWeightedCommissionClaimCode(item.Code)
}
