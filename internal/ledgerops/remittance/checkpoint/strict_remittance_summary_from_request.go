package checkpoint

import (
	settlementsettlementrequest "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/settlementrequest"
)

func SummarizeManualSettlementRequestsForSummary(items []*settlementsettlementrequest.ManualSettlementRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveStrictRemittanceSummariesFromRequest(items []*settlementsettlementrequest.ManualSettlementRequest) []*StrictRemittanceSummary {
	out := []*StrictRemittanceSummary{}
	for _, item := range items {
		derived := NewStrictRemittanceSummary(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreStrictRemittanceSummary(item *StrictRemittanceSummary) float64 {
	return settlementsettlementrequest.ManualSettlementRequestWeight(4, true)
}
