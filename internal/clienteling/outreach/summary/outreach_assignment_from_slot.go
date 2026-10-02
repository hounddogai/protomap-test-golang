package summary

import (
	preferenceslot "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/slot"
)

func SummarizePreferenceSlotsForAssignment(items []*preferenceslot.PreferenceSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveOutreachAssignmentsFromSlot(items []*preferenceslot.PreferenceSlot) []*OutreachAssignment {
	out := []*OutreachAssignment{}
	for _, item := range items {
		derived := NewOutreachAssignment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}
