package slot

import (
	settlementsettlementrequest "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/settlementrequest"
)

func SummarizeTieredSettlementEntriesForException(items []*settlementsettlementrequest.TieredSettlementEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveManualReconciliationExceptionsFromEntry(items []*settlementsettlementrequest.TieredSettlementEntry) []*ManualReconciliationException {
	out := []*ManualReconciliationException{}
	for _, item := range items {
		derived := NewManualReconciliationException(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveManualReconciliationException(item *ManualReconciliationException) float64 {
	return settlementsettlementrequest.ManualSettlementRequestWeight(7, true)
}
