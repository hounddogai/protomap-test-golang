package adaptivechurndraft

import (
	basketbudget "github.com/hounddogai/protomap-test-golang/internal/insights/basket/budget"
)

func SummarizePrimaryBasketDigestsForSnapshot(items []*basketbudget.PrimaryBasketDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveFallbackChurnSnapshotsFromDigest(items []*basketbudget.PrimaryBasketDigest) []*FallbackChurnSnapshot {
	out := []*FallbackChurnSnapshot{}
	for _, item := range items {
		derived := NewFallbackChurnSnapshot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyFallbackChurnSnapshot(item *FallbackChurnSnapshot) string {
	return basketbudget.NormalizeDefaultBasketEstimateCode(item.Code)
}
