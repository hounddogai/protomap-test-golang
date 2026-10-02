package threshold

import (
	catalogfeedbudget "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/budget"
)

func SummarizeCatalogFeedBudgetsForOverride(items []*catalogfeedbudget.CatalogFeedBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveGlobalDisputeOverridesFromBudget(items []*catalogfeedbudget.CatalogFeedBudget) []*GlobalDisputeOverride {
	out := []*GlobalDisputeOverride{}
	for _, item := range items {
		derived := NewGlobalDisputeOverride(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyGlobalDisputeOverride(item *GlobalDisputeOverride) string {
	return catalogfeedbudget.ClassifyCatalogFeedBudget(item.NetVolume())
}
