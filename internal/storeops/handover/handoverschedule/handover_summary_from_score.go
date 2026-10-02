package handoverschedule

import (
	handoverscore "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/score"
)

func SummarizeHandoverScoresForSummary(items []*handoverscore.HandoverScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveHandoverSummariesFromScore(items []*handoverscore.HandoverScore) []*HandoverSummary {
	out := []*HandoverSummary{}
	for _, item := range items {
		derived := NewHandoverSummary(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreHandoverSummary(item *HandoverSummary) float64 {
	return handoverscore.HandoverScoreWeight(2, true)
}
