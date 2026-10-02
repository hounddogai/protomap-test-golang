package request

import (
	handoffmilestone "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/milestone"
)

func SummarizeDefaultHandoffExceptionsForVariance(items []*handoffmilestone.DefaultHandoffException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveHandoffVariancesFromException(items []*handoffmilestone.DefaultHandoffException) []*HandoffVariance {
	out := []*HandoffVariance{}
	for _, item := range items {
		derived := NewHandoffVariance(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleHandoffVariance(item *HandoffVariance) string {
	return handoffmilestone.NormalizeDefaultHandoffExceptionCode(item.Code)
}
