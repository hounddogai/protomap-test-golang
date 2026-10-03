package bundle

import (
	shrinkshrinkpreference "github.com/hounddogai/protomap-test-golang/internal/storeops/shrink/shrinkpreference"
)

func SummarizeShrinkAgreementsForBundle(items []*shrinkshrinkpreference.ShrinkAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveMarkdownBundlesFromAgreement(items []*shrinkshrinkpreference.ShrinkAgreement) []*MarkdownBundle {
	out := []*MarkdownBundle{}
	for _, item := range items {
		derived := NewMarkdownBundle(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateMarkdownBundle(item *MarkdownBundle) string {
	return shrinkshrinkpreference.RegionalShrinkAgreementBucket(item.EffectiveVolume())
}
