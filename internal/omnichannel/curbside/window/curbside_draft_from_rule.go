package window

import (
	endlessaisleforecast "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/forecast"
)

func SummarizeEndlessAisleRulesForDraft(items []*endlessaisleforecast.EndlessAisleRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveCurbsideDraftsFromRule(items []*endlessaisleforecast.EndlessAisleRule) []*CurbsideDraft {
	out := []*CurbsideDraft{}
	for _, item := range items {
		derived := NewCurbsideDraft(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitCurbsideDraft(item *CurbsideDraft) float64 {
	return endlessaisleforecast.EndlessAisleScoreWeight(2, true)
}
