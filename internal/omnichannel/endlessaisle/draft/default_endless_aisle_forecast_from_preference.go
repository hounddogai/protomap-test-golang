package draft

import (
	endlessaislegroup "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/group"
)

func SummarizeEndlessAislePreferencesForForecast(items []*endlessaislegroup.EndlessAislePreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveDefaultEndlessAisleForecastsFromPreference(items []*endlessaislegroup.EndlessAislePreference) []*DefaultEndlessAisleForecast {
	out := []*DefaultEndlessAisleForecast{}
	for _, item := range items {
		derived := NewDefaultEndlessAisleForecast(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceDefaultEndlessAisleForecast(item *DefaultEndlessAisleForecast) string {
	return endlessaislegroup.ClassifyEndlessAisleThreshold(item.EffectiveValue())
}
