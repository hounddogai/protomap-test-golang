package digest

import (
	endlessaisleforecast "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/forecast"
)

func SummarizeEndlessAisleForecastsForDigest(items []*endlessaisleforecast.EndlessAisleForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveHandoffDigestsFromForecast(items []*endlessaisleforecast.EndlessAisleForecast) []*HandoffDigest {
	out := []*HandoffDigest{}
	for _, item := range items {
		derived := NewHandoffDigest(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyHandoffDigest(item *HandoffDigest) string {
	return endlessaisleforecast.EndlessAisleScoreBucket(item.ProjectedVolume())
}
