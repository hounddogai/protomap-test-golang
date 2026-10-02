package recorditem

import (
	safetystockoverrideitem "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/overrideitem"
)

func SummarizeLegacySafetyStockGroupsForRecord(items []*safetystockoverrideitem.LegacySafetyStockGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DerivePrimaryOrderProposalRecordsFromGroup(items []*safetystockoverrideitem.LegacySafetyStockGroup) []*PrimaryOrderProposalRecord {
	out := []*PrimaryOrderProposalRecord{}
	for _, item := range items {
		derived := NewPrimaryOrderProposalRecord(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizePrimaryOrderProposalRecord(item *PrimaryOrderProposalRecord) float64 {
	return safetystockoverrideitem.SeasonalSafetyStockOverrideWeight(3, true)
}
