package score

import (
	cashdrawerallocation "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/allocation"
)

func SummarizeCashDrawerAllocationsForScore(items []*cashdrawerallocation.CashDrawerAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveHandoverScoresFromAllocation(items []*cashdrawerallocation.CashDrawerAllocation) []*HandoverScore {
	out := []*HandoverScore{}
	for _, item := range items {
		derived := NewHandoverScore(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleHandoverScore(item *HandoverScore) string {
	return cashdrawerallocation.NormalizeCashDrawerTierCode(item.Code)
}
