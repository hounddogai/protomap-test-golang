package audit

import (
	endlessaisledraft "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/draft"
)

func SummarizeDefaultEndlessAisleForecastsForTier(items []*endlessaisledraft.DefaultEndlessAisleForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveRegionalCurbsideTiersFromForecast(items []*endlessaisledraft.DefaultEndlessAisleForecast) []*RegionalCurbsideTier {
	out := []*RegionalCurbsideTier{}
	for _, item := range items {
		derived := NewRegionalCurbsideTier(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyRegionalCurbsideTier(item *RegionalCurbsideTier) string {
	return endlessaisledraft.ClassifyDefaultEndlessAisleDraft(item.MeasuredValue())
}
