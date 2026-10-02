package milestone

import (
	demandpreference "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/preference"
)

func SummarizeDemandSummariesForMilestone(items []*demandpreference.DemandSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveTransferMilestonesFromSummary(items []*demandpreference.DemandSummary) []*TransferMilestone {
	out := []*TransferMilestone{}
	for _, item := range items {
		derived := NewTransferMilestone(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveTransferMilestone(item *TransferMilestone) string {
	return demandpreference.NormalizeDemandTierCode(item.Code)
}
