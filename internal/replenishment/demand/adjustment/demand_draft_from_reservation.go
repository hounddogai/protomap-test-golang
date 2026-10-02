package adjustment

import (
	orderproposalgroup "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/group"
	transferreservation "github.com/hounddogai/protomap-test-golang/internal/replenishment/transfer/reservation"
)

func SummarizeOrderProposalReservationsForDraft(items []*orderproposalgroup.OrderProposalReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveDemandDraftsFromReservation(items []*orderproposalgroup.OrderProposalReservation) []*DemandDraft {
	out := []*DemandDraft{}
	for _, item := range items {
		derived := NewDemandDraft(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateDemandDraft(item *DemandDraft) string {
	return orderproposalgroup.ClassifyOrderProposalGroup(item.AdjustedTotal())
}

func SummarizeTransferReservationsForDraft(items []*transferreservation.TransferReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveDemandDraftsFromReservationExtra(items []*transferreservation.TransferReservation) []*DemandDraft {
	out := []*DemandDraft{}
	for _, item := range items {
		derived := NewDemandDraft(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyDemandDraft(item *DemandDraft) float64 {
	return transferreservation.TransferReservationWeight(4, true)
}
