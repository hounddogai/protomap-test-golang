package ledger

import (
	journalagreement "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/agreement"
)

func SummarizeLegacyJournalEstimatesForBundle(items []*journalagreement.LegacyJournalEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveGlobalAccrualBundlesFromEstimate(items []*journalagreement.LegacyJournalEstimate) []*GlobalAccrualBundle {
	out := []*GlobalAccrualBundle{}
	for _, item := range items {
		derived := NewGlobalAccrualBundle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceGlobalAccrualBundle(item *GlobalAccrualBundle) string {
	return journalagreement.NormalizeJournalRuleCode(item.Code)
}
