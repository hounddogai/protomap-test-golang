package slot

import (
	demandslot "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/slot"
)

func SummarizeDemandProposalsForCycle(items []*demandslot.DemandProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveTransferCyclesFromProposal(items []*demandslot.DemandProposal) []*TransferCycle {
	out := []*TransferCycle{}
	for _, item := range items {
		derived := NewTransferCycle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileTransferCycle(item *TransferCycle) float64 {
	return demandslot.DemandScoreWeight(1, true)
}
