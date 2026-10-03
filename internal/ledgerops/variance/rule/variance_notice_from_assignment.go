package rule

import (
	accrualagreement "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/agreement"
)

func SummarizeScheduledAccrualAssignmentsForNotice(items []*accrualagreement.ScheduledAccrualAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveVarianceNoticesFromAssignment(items []*accrualagreement.ScheduledAccrualAssignment) []*VarianceNotice {
	out := []*VarianceNotice{}
	for _, item := range items {
		derived := NewVarianceNotice(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeVarianceNotice(item *VarianceNotice) float64 {
	return accrualagreement.ScheduledAccrualAssignmentWeight(5, true)
}
