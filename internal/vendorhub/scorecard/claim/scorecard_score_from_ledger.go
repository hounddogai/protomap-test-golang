package claim

import (
	rebatebaseline "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/baseline"
)

func SummarizeRebateLedgersForScore(items []*rebatebaseline.RebateLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveScorecardScoresFromLedger(items []*rebatebaseline.RebateLedger) []*ScorecardScore {
	out := []*ScorecardScore{}
	for _, item := range items {
		derived := NewScorecardScore(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignScorecardScore(item *ScorecardScore) string {
	return rebatebaseline.NormalizeRebateLedgerCode(item.Code)
}
