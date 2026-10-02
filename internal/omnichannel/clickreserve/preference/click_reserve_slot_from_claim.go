package preference

import (
	endlessaisleclaim "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/claim"
)

func SummarizeEndlessAisleClaimsForSlot(items []*endlessaisleclaim.EndlessAisleClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveClickReserveSlotsFromClaim(items []*endlessaisleclaim.EndlessAisleClaim) []*ClickReserveSlot {
	out := []*ClickReserveSlot{}
	for _, item := range items {
		derived := NewClickReserveSlot(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleClickReserveSlot(item *ClickReserveSlot) float64 {
	return endlessaisleclaim.EndlessAisleClaimWeight(1, true)
}
