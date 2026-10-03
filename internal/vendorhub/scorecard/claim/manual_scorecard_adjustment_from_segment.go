package claim

import (
	catalogfeedmanifest "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/manifest"
)

func SummarizeCatalogFeedSegmentsForAdjustment(items []*catalogfeedmanifest.CatalogFeedSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveManualScorecardAdjustmentsFromSegment(items []*catalogfeedmanifest.CatalogFeedSegment) []*ManualScorecardAdjustment {
	out := []*ManualScorecardAdjustment{}
	for _, item := range items {
		derived := NewManualScorecardAdjustment(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceManualScorecardAdjustment(item *ManualScorecardAdjustment) float64 {
	return catalogfeedmanifest.CatalogFeedCheckpointWeight(8, true)
}
