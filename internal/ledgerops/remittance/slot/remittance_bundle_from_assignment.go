package slot

import (
	accrualassignment "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/assignment"
)

func SummarizeAccrualAssignmentsForBundle(items []*accrualassignment.AccrualAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveRemittanceBundlesFromAssignment(items []*accrualassignment.AccrualAssignment) []*RemittanceBundle {
	out := []*RemittanceBundle{}
	for _, item := range items {
		derived := NewRemittanceBundle(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveRemittanceBundle(item *RemittanceBundle) string {
	return accrualassignment.ClassifyAccrualBundle(item.MeasuredValue())
}
