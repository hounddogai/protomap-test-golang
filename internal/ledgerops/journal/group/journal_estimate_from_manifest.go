package group

import (
	settlementmanifest "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/manifest"
)

func SummarizeSettlementManifestsForEstimate(items []*settlementmanifest.SettlementManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveJournalEstimatesFromManifest(items []*settlementmanifest.SettlementManifest) []*JournalEstimate {
	out := []*JournalEstimate{}
	for _, item := range items {
		derived := NewJournalEstimate(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignJournalEstimate(item *JournalEstimate) string {
	return settlementmanifest.SettlementTierBucket(item.EffectiveExposure())
}
