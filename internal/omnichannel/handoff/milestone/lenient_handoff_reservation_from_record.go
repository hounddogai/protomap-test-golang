package milestone

import (
	clickreserverecorditem "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/recorditem"
)

func SummarizeClickReserveRecordsForReservation(items []*clickreserverecorditem.ClickReserveRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveLenientHandoffReservationsFromRecord(items []*clickreserverecorditem.ClickReserveRecord) []*LenientHandoffReservation {
	out := []*LenientHandoffReservation{}
	for _, item := range items {
		derived := NewLenientHandoffReservation(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankLenientHandoffReservation(item *LenientHandoffReservation) string {
	return clickreserverecorditem.ClassifyClickReserveRecord(item.MeasuredValue())
}
