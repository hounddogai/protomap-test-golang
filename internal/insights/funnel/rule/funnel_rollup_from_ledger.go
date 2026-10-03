package rule

import (
	upliftledger "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/ledger"
)

func SummarizeUpliftLedgersForRollup(items []*upliftledger.UpliftLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFunnelRollupsFromLedger(items []*upliftledger.UpliftLedger) []*FunnelRollup {
	out := []*FunnelRollup{}
	for _, item := range items {
		derived := NewFunnelRollup(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreFunnelRollup(item *FunnelRollup) string {
	return upliftledger.NormalizeUpliftLedgerCode(item.Code)
}
