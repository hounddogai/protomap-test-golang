package variance

import (
	scorecardbaseline "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/baseline"
)

func SummarizeScorecardDraftsForVariance(items []*scorecardbaseline.ScorecardDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveCatalogFeedVariancesFromDraft(items []*scorecardbaseline.ScorecardDraft) []*CatalogFeedVariance {
	out := []*CatalogFeedVariance{}
	for _, item := range items {
		derived := NewCatalogFeedVariance(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveCatalogFeedVariance(item *CatalogFeedVariance) float64 {
	return scorecardbaseline.AdaptiveScorecardSummaryWeight(6, true)
}
