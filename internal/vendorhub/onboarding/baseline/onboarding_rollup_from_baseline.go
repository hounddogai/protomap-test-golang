package baseline

import (
	catalogfeedreview "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/review"
)

func SummarizeCatalogFeedBaselinesForRollup(items []*catalogfeedreview.CatalogFeedBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveOnboardingRollupsFromBaseline(items []*catalogfeedreview.CatalogFeedBaseline) []*OnboardingRollup {
	out := []*OnboardingRollup{}
	for _, item := range items {
		derived := NewOnboardingRollup(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateOnboardingRollup(item *OnboardingRollup) string {
	return catalogfeedreview.CatalogFeedExceptionBucket(item.MeasuredValue())
}
