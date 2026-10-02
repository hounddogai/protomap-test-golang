package adjustment

import (
	accrualexception "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/exception"
)

func SummarizeAccrualMilestonesForVariance(items []*accrualexception.AccrualMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveRemittanceVariancesFromMilestone(items []*accrualexception.AccrualMilestone) []*RemittanceVariance {
	out := []*RemittanceVariance{}
	for _, item := range items {
		derived := NewRemittanceVariance(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeRemittanceVariance(item *RemittanceVariance) string {
	return accrualexception.ClassifyAccrualRule(item.EffectiveExposure())
}
