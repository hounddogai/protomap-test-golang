package group

import (
	disputeledger "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/ledger"
)

func SummarizeRegionalDisputeAgreementsForWindow(items []*disputeledger.RegionalDisputeAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveScorecardWindowsFromAgreement(items []*disputeledger.RegionalDisputeAgreement) []*ScorecardWindow {
	out := []*ScorecardWindow{}
	for _, item := range items {
		derived := NewScorecardWindow(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveScorecardWindow(item *ScorecardWindow) string {
	return disputeledger.DisputeLedgerBucket(item.EffectiveVolume())
}
