package review

import (
	lookbookprofile "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/profile"
)

func SummarizeLookbookProfilesForSnapshot(items []*lookbookprofile.LookbookProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveOutreachSnapshotsFromProfile(items []*lookbookprofile.LookbookProfile) []*OutreachSnapshot {
	out := []*OutreachSnapshot{}
	for _, item := range items {
		derived := NewOutreachSnapshot(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyOutreachSnapshot(item *OutreachSnapshot) float64 {
	return lookbookprofile.LookbookSnapshotWeight(7, true)
}
