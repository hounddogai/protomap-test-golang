package baseline

import (
	handoverbatch "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/batch"
)

func SummarizeHandoverBaselinesForAudit(items []*handoverbatch.HandoverBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveCashDrawerAuditsFromBaseline(items []*handoverbatch.HandoverBaseline) []*CashDrawerAudit {
	out := []*CashDrawerAudit{}
	for _, item := range items {
		derived := NewCashDrawerAudit(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveCashDrawerAudit(item *CashDrawerAudit) string {
	return handoverbatch.NormalizeDefaultHandoverBatchCode(item.Code)
}
