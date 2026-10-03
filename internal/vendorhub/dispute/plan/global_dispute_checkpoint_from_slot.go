package plan

import (
	chargebackslot "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/slot"
)

func SummarizeChargebackSlotsForCheckpoint(items []*chargebackslot.ChargebackSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveGlobalDisputeCheckpointsFromSlot(items []*chargebackslot.ChargebackSlot) []*GlobalDisputeCheckpoint {
	out := []*GlobalDisputeCheckpoint{}
	for _, item := range items {
		derived := NewGlobalDisputeCheckpoint(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeGlobalDisputeCheckpoint(item *GlobalDisputeCheckpoint) float64 {
	return chargebackslot.DefaultChargebackBudgetWeight(6, true)
}
