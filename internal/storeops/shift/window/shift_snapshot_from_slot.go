package window

import (
	handoverledger "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/ledger"
)

func SummarizeHandoverSlotsForSnapshot(items []*handoverledger.HandoverSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveShiftSnapshotsFromSlot(items []*handoverledger.HandoverSlot) []*ShiftSnapshot {
	out := []*ShiftSnapshot{}
	for _, item := range items {
		derived := NewShiftSnapshot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveShiftSnapshot(item *ShiftSnapshot) string {
	return handoverledger.ClassifyHandoverLedger(item.WeightedTotal())
}
