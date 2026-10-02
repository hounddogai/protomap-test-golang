package window

import (
	clickreservetier "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/tier"
)

func SummarizeGlobalClickReserveReservationsForWindow(items []*clickreservetier.GlobalClickReserveReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDefaultEndlessAisleWindowsFromReservation(items []*clickreservetier.GlobalClickReserveReservation) []*DefaultEndlessAisleWindow {
	out := []*DefaultEndlessAisleWindow{}
	for _, item := range items {
		derived := NewDefaultEndlessAisleWindow(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeDefaultEndlessAisleWindow(item *DefaultEndlessAisleWindow) string {
	return clickreservetier.GlobalClickReserveReservationBucket(item.EffectiveExposure())
}
