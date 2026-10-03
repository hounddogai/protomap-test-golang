package ledger

import (
	handoffhandoffpolicy "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/handoffpolicy"
)

func SummarizeLegacyHandoffPoliciesForSlot(items []*handoffhandoffpolicy.LegacyHandoffPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DerivePendingClickReserveSlotsFromPolicy(items []*handoffhandoffpolicy.LegacyHandoffPolicy) []*PendingClickReserveSlot {
	out := []*PendingClickReserveSlot{}
	for _, item := range items {
		derived := NewPendingClickReserveSlot(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectPendingClickReserveSlot(item *PendingClickReserveSlot) float64 {
	return handoffhandoffpolicy.LegacyHandoffPolicyWeight(5, true)
}
