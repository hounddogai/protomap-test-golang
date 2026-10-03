package reserverecord

import (
	clickreserverecorditem "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/recorditem"
)

func SummarizeClickReserveScoresForRecord(items []*clickreserverecorditem.ClickReserveScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveStrictClickReserveRecordsFromScore(items []*clickreserverecorditem.ClickReserveScore) []*StrictClickReserveRecord {
	out := []*StrictClickReserveRecord{}
	for _, item := range items {
		derived := NewStrictClickReserveRecord(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeStrictClickReserveRecord(item *StrictClickReserveRecord) string {
	return clickreserverecorditem.ClassifyClickReserveRecord(item.ProjectedExposure())
}
