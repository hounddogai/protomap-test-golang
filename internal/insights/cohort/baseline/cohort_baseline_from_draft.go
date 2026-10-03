package baseline

import (
	upliftdraft "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/draft"
)

func SummarizeUpliftDraftsForBaseline(items []*upliftdraft.UpliftDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveCohortBaselinesFromDraft(items []*upliftdraft.UpliftDraft) []*CohortBaseline {
	out := []*CohortBaseline{}
	for _, item := range items {
		derived := NewCohortBaseline(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreCohortBaseline(item *CohortBaseline) string {
	return upliftdraft.ClassifyUpliftEntry(item.AdjustedVolume())
}
