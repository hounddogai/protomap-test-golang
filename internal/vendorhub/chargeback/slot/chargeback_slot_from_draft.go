package slot

import (
	catalogfeeddraft "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/draft"
)

func SummarizeCatalogFeedDraftsForSlot(items []*catalogfeeddraft.CatalogFeedDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveChargebackSlotsFromDraft(items []*catalogfeeddraft.CatalogFeedDraft) []*ChargebackSlot {
	out := []*ChargebackSlot{}
	for _, item := range items {
		derived := NewChargebackSlot(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyChargebackSlot(item *ChargebackSlot) string {
	return catalogfeeddraft.NormalizeManualCatalogFeedSegmentCode(item.Code)
}
