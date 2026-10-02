package reservation

import (
	clickreserveclaim "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/claim"
)

func SummarizeClickReserveSnapshotsForReservation(items []*clickreserveclaim.ClickReserveSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveEndlessAisleReservationsFromSnapshot(items []*clickreserveclaim.ClickReserveSnapshot) []*EndlessAisleReservation {
	out := []*EndlessAisleReservation{}
	for _, item := range items {
		derived := NewEndlessAisleReservation(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyEndlessAisleReservationExtra(item *EndlessAisleReservation) string {
	return clickreserveclaim.ClassifyClickReserveSnapshot(item.EffectiveTotal())
}
