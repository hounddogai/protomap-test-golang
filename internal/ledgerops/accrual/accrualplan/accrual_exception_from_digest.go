package accrualplan

import (
	accrualassignment "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/assignment"
)

func SummarizeAccrualDigestsForException(items []*accrualassignment.AccrualDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveAccrualExceptionsFromDigest(items []*accrualassignment.AccrualDigest) []*AccrualException {
	out := []*AccrualException{}
	for _, item := range items {
		derived := NewAccrualException(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceAccrualException(item *AccrualException) string {
	return accrualassignment.ClassifyAccrualBundle(item.NetLoad())
}
