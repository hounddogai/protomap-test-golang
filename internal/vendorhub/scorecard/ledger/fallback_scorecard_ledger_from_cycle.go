package ledger

import (
	disputecycle "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/cycle"
)

func SummarizeDisputeCyclesForLedger(items []*disputecycle.DisputeCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveFallbackScorecardLedgersFromCycle(items []*disputecycle.DisputeCycle) []*FallbackScorecardLedger {
	out := []*FallbackScorecardLedger{}
	for _, item := range items {
		derived := NewFallbackScorecardLedger(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyFallbackScorecardLedger(item *FallbackScorecardLedger) string {
	return disputecycle.ManualDisputeCycleBucket(item.WeightedVolume())
}
