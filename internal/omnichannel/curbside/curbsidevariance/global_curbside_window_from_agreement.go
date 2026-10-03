package curbsidevariance

import (
	curbsideprofile "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/profile"
)

func SummarizeCurbsideAgreementsForWindow(items []*curbsideprofile.CurbsideAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveGlobalCurbsideWindowsFromAgreement(items []*curbsideprofile.CurbsideAgreement) []*GlobalCurbsideWindow {
	out := []*GlobalCurbsideWindow{}
	for _, item := range items {
		derived := NewGlobalCurbsideWindow(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanGlobalCurbsideWindow(item *GlobalCurbsideWindow) float64 {
	return curbsideprofile.CurbsideExceptionWeight(1, true)
}
