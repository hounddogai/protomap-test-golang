package reserverecord

import (
	handoffmilestone "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/milestone"
)

func SummarizeLenientHandoffReservationsForLedger(items []*handoffmilestone.LenientHandoffReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveBatchedClickReserveLedgersFromReservation(items []*handoffmilestone.LenientHandoffReservation) []*BatchedClickReserveLedger {
	out := []*BatchedClickReserveLedger{}
	for _, item := range items {
		derived := NewBatchedClickReserveLedger(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyBatchedClickReserveLedger(item *BatchedClickReserveLedger) string {
	return handoffmilestone.NormalizeDefaultHandoffExceptionCode(item.Code)
}
