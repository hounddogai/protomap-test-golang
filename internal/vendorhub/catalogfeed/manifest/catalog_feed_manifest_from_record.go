package manifest

import (
	catalogfeedbudget "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/budget"
)

func SummarizeCatalogFeedRecordsForManifest(items []*catalogfeedbudget.CatalogFeedRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveCatalogFeedManifestsFromRecord(items []*catalogfeedbudget.CatalogFeedRecord) []*CatalogFeedManifest {
	out := []*CatalogFeedManifest{}
	for _, item := range items {
		derived := NewCatalogFeedManifest(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanCatalogFeedManifest(item *CatalogFeedManifest) string {
	return catalogfeedbudget.ClassifyCatalogFeedBudget(item.ProjectedVolume())
}
