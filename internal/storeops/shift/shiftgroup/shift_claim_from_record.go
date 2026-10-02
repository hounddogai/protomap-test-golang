package shiftgroup

import (
	handoverrecorditem "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/recorditem"
)

func SummarizeHandoverRecordsForClaim(items []*handoverrecorditem.HandoverRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveShiftClaimsFromRecord(items []*handoverrecorditem.HandoverRecord) []*ShiftClaim {
	out := []*ShiftClaim{}
	for _, item := range items {
		derived := NewShiftClaim(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchShiftClaim(item *ShiftClaim) string {
	return handoverrecorditem.HandoverProfileBucket(item.MeasuredValue())
}
