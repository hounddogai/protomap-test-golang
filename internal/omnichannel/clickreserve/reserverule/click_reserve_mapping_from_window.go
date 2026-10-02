package reserverule

import (
	curbsidewindow "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/window"
)

func SummarizeFallbackCurbsideWindowsForMapping(items []*curbsidewindow.FallbackCurbsideWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveClickReserveMappingsFromWindow(items []*curbsidewindow.FallbackCurbsideWindow) []*ClickReserveMapping {
	out := []*ClickReserveMapping{}
	for _, item := range items {
		derived := NewClickReserveMapping(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileClickReserveMapping(item *ClickReserveMapping) string {
	return curbsidewindow.NormalizeCurbsideDraftCode(item.Code)
}
