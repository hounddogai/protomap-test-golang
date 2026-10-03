package preference

import (
	safetystockreservation "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/reservation"
)

func SummarizeSafetyStockDigestsForTier(items []*safetystockreservation.SafetyStockDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveDemandTiersFromDigest(items []*safetystockreservation.SafetyStockDigest) []*DemandTier {
	out := []*DemandTier{}
	for _, item := range items {
		derived := NewDemandTier(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyDemandTier(item *DemandTier) string {
	return safetystockreservation.ClassifySafetyStockReservation(item.NetLoad())
}
