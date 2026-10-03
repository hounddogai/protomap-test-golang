package budget

import (
	pickupslotexception "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/exception"
)

func SummarizePickupSlotEstimatesForBudget(items []*pickupslotexception.PickupSlotEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveCurbsideBudgetsFromEstimate(items []*pickupslotexception.PickupSlotEstimate) []*CurbsideBudget {
	out := []*CurbsideBudget{}
	for _, item := range items {
		derived := NewCurbsideBudget(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanCurbsideBudget(item *CurbsideBudget) string {
	return pickupslotexception.ClassifyPickupSlotException(item.AdjustedVolume())
}
