package rollup

import (
	accrualagreement "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/agreement"
)

func SummarizeScheduledAccrualAssignmentsForAudit(items []*accrualagreement.ScheduledAccrualAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveStrictRemittanceAuditsFromAssignment(items []*accrualagreement.ScheduledAccrualAssignment) []*StrictRemittanceAudit {
	out := []*StrictRemittanceAudit{}
	for _, item := range items {
		derived := NewStrictRemittanceAudit(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeStrictRemittanceAudit(item *StrictRemittanceAudit) float64 {
	return accrualagreement.SeasonalAccrualClaimWeight(7, true)
}
