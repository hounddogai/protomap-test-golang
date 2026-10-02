package quota

import (
	rebaterecorditem "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/recorditem"
)

func SummarizeSeasonalRebateRecordsForProfile(items []*rebaterecorditem.SeasonalRebateRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveChargebackProfilesFromRecord(items []*rebaterecorditem.SeasonalRebateRecord) []*ChargebackProfile {
	out := []*ChargebackProfile{}
	for _, item := range items {
		derived := NewChargebackProfile(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankChargebackProfile(item *ChargebackProfile) string {
	return rebaterecorditem.ClassifySeasonalRebateRecord(item.WeightedLoad())
}
