package entry

import (
	outreachreview "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/review"
)

func SummarizeOutreachSnapshotsForEntry(items []*outreachreview.OutreachSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveTieredStylistEntriesFromSnapshot(items []*outreachreview.OutreachSnapshot) []*TieredStylistEntry {
	out := []*TieredStylistEntry{}
	for _, item := range items {
		derived := NewTieredStylistEntry(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeTieredStylistEntry(item *TieredStylistEntry) string {
	return outreachreview.NormalizeOutreachReviewCode(item.Code)
}
