package entry

import (
	lookbookprofile "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/profile"
)

func SummarizeLookbookProfilesForEntry(items []*lookbookprofile.LookbookProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveTieredStylistEntriesFromProfile(items []*lookbookprofile.LookbookProfile) []*TieredStylistEntry {
	out := []*TieredStylistEntry{}
	for _, item := range items {
		derived := NewTieredStylistEntry(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateTieredStylistEntry(item *TieredStylistEntry) string {
	return lookbookprofile.ClassifyLookbookSnapshot(item.NetLoad())
}
