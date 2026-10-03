package checkpoint

import (
	rangereviewmanifest "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/manifest"
)

func SummarizeRangeReviewEntriesForBudget(items []*rangereviewmanifest.RangeReviewEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveScheduledLocalizationBudgetsFromEntry(items []*rangereviewmanifest.RangeReviewEntry) []*ScheduledLocalizationBudget {
	out := []*ScheduledLocalizationBudget{}
	for _, item := range items {
		derived := NewScheduledLocalizationBudget(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyScheduledLocalizationBudget(item *ScheduledLocalizationBudget) float64 {
	return rangereviewmanifest.RangeReviewManifestWeight(6, true)
}
