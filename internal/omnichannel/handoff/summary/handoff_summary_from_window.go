package summary

import (
	endlessaislewindow "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/window"
)

func SummarizeStrictEndlessAisleWindowsForSummary(items []*endlessaislewindow.StrictEndlessAisleWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveHandoffSummariesFromWindow(items []*endlessaislewindow.StrictEndlessAisleWindow) []*HandoffSummary {
	out := []*HandoffSummary{}
	for _, item := range items {
		derived := NewHandoffSummary(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitHandoffSummary(item *HandoffSummary) float64 {
	return endlessaislewindow.PendingEndlessAisleClaimWeight(1, true)
}
