package group

import (
	accrualthreshold "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/threshold"
)

func SummarizeBatchedAccrualThresholdsForAllocation(items []*accrualthreshold.BatchedAccrualThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveRegionalReconciliationAllocationsFromThreshold(items []*accrualthreshold.BatchedAccrualThreshold) []*RegionalReconciliationAllocation {
	out := []*RegionalReconciliationAllocation{}
	for _, item := range items {
		derived := NewRegionalReconciliationAllocation(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankRegionalReconciliationAllocation(item *RegionalReconciliationAllocation) string {
	return accrualthreshold.ClassifyBatchedAccrualThreshold(item.NetLoad())
}
