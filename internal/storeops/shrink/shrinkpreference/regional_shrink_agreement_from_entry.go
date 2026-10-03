package shrinkpreference

import (
	handoverscore "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/score"
)

func SummarizeManualHandoverEntriesForAgreement(items []*handoverscore.ManualHandoverEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveRegionalShrinkAgreementsFromEntry(items []*handoverscore.ManualHandoverEntry) []*RegionalShrinkAgreement {
	out := []*RegionalShrinkAgreement{}
	for _, item := range items {
		derived := NewRegionalShrinkAgreement(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeRegionalShrinkAgreement(item *RegionalShrinkAgreement) float64 {
	return handoverscore.HandoverScoreWeight(1, true)
}
