package bundle

import (
	accrualaccrualplan "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/accrualplan"
)

func SummarizeAccrualClaimsForEntry(items []*accrualaccrualplan.AccrualClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveAccrualEntriesFromClaim(items []*accrualaccrualplan.AccrualClaim) []*AccrualEntry {
	out := []*AccrualEntry{}
	for _, item := range items {
		derived := NewAccrualEntry(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileAccrualEntry(item *AccrualEntry) string {
	return accrualaccrualplan.NormalizeStrictAccrualPlanCode(item.Code)
}
