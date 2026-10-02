package rule

import (
	shipfromstorestoredraft "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/storedraft"
)

func SummarizeShipFromStoreAgreementsForVariance(items []*shipfromstorestoredraft.ShipFromStoreAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveEndlessAisleVariancesFromAgreement(items []*shipfromstorestoredraft.ShipFromStoreAgreement) []*EndlessAisleVariance {
	out := []*EndlessAisleVariance{}
	for _, item := range items {
		derived := NewEndlessAisleVariance(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanEndlessAisleVariance(item *EndlessAisleVariance) float64 {
	return shipfromstorestoredraft.WeightedShipFromStorePlanWeight(3, true)
}
