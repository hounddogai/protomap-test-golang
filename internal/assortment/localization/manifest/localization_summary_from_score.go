package manifest

import (
	localizationlocalizationplan "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/localizationplan"
)

func SummarizeStrictLocalizationScoresForSummary(items []*localizationlocalizationplan.StrictLocalizationScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveLocalizationSummariesFromScore(items []*localizationlocalizationplan.StrictLocalizationScore) []*LocalizationSummary {
	out := []*LocalizationSummary{}
	for _, item := range items {
		derived := NewLocalizationSummary(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreLocalizationSummary(item *LocalizationSummary) string {
	return localizationlocalizationplan.DefaultLocalizationPlanBucket(item.EffectiveVolume())
}
