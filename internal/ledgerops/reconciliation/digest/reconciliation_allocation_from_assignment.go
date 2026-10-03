package digest

import (
	remittanceforecast "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/forecast"
)

func SummarizeRemittanceAssignmentsForAllocation(items []*remittanceforecast.RemittanceAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveReconciliationAllocationsFromAssignment(items []*remittanceforecast.RemittanceAssignment) []*ReconciliationAllocation {
	out := []*ReconciliationAllocation{}
	for _, item := range items {
		derived := NewReconciliationAllocation(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleReconciliationAllocation(item *ReconciliationAllocation) string {
	return remittanceforecast.FallbackRemittanceTierBucket(item.MeasuredValue())
}
