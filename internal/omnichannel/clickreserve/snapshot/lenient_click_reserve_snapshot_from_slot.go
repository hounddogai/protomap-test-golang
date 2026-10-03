package snapshot

import (
	endlessaisleaisleslot "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/aisleslot"
)

func SummarizeRegionalEndlessAisleSlotsForSnapshot(items []*endlessaisleaisleslot.RegionalEndlessAisleSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveLenientClickReserveSnapshotsFromSlot(items []*endlessaisleaisleslot.RegionalEndlessAisleSlot) []*LenientClickReserveSnapshot {
	out := []*LenientClickReserveSnapshot{}
	for _, item := range items {
		derived := NewLenientClickReserveSnapshot(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignLenientClickReserveSnapshot(item *LenientClickReserveSnapshot) string {
	return endlessaisleaisleslot.ClassifyEndlessAisleWindow(item.WeightedTotal())
}
