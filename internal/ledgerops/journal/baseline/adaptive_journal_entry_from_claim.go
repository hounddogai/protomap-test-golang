package baseline

import (
	variancesegment "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/segment"
)

func SummarizeFallbackVarianceClaimsForEntry(items []*variancesegment.FallbackVarianceClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveAdaptiveJournalEntriesFromClaim(items []*variancesegment.FallbackVarianceClaim) []*AdaptiveJournalEntry {
	out := []*AdaptiveJournalEntry{}
	for _, item := range items {
		derived := NewAdaptiveJournalEntry(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeAdaptiveJournalEntry(item *AdaptiveJournalEntry) string {
	return variancesegment.ClassifyFallbackVarianceClaim(item.EffectiveVolume())
}
