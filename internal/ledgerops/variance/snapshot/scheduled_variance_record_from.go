package snapshot

import (
	accrualthreshold "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/threshold"
)

func SummarizeRollingAccrualPoliciesForRecord(items []*accrualthreshold.RollingAccrualPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveScheduledVarianceRecordsFromPolicy(items []*accrualthreshold.RollingAccrualPolicy) []*ScheduledVarianceRecord {
	out := []*ScheduledVarianceRecord{}
	for _, item := range items {
		derived := NewScheduledVarianceRecord(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeScheduledVarianceRecord(item *ScheduledVarianceRecord) float64 {
	return accrualthreshold.BatchedAccrualThresholdWeight(1, true)
}
