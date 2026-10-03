package milestone

import (
	catalogfeedbundle "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/bundle"
)

func SummarizeCatalogFeedTemplatesForRecord(items []*catalogfeedbundle.CatalogFeedTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveLenientRebateRecordsFromTemplate(items []*catalogfeedbundle.CatalogFeedTemplate) []*LenientRebateRecord {
	out := []*LenientRebateRecord{}
	for _, item := range items {
		derived := NewLenientRebateRecord(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignLenientRebateRecord(item *LenientRebateRecord) string {
	return catalogfeedbundle.RegionalCatalogFeedMilestoneBucket(item.NetLoad())
}
