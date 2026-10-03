package recorditem

import (
	orderproposalcycle "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/cycle"
)

func SummarizeOrderProposalRecordsForReservation(items []*orderproposalcycle.OrderProposalRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveManualOrderProposalReservationsFromRecord(items []*orderproposalcycle.OrderProposalRecord) []*ManualOrderProposalReservation {
	out := []*ManualOrderProposalReservation{}
	for _, item := range items {
		derived := NewManualOrderProposalReservation(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchManualOrderProposalReservation(item *ManualOrderProposalReservation) float64 {
	return orderproposalcycle.OrderProposalCycleWeight(8, true)
}
