package proposal

import (
	basketwindow "github.com/hounddogai/protomap-test-golang/internal/insights/basket/window"
)

func SummarizeBasketSnapshotsForProposal(items []*basketwindow.BasketSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveUpliftProposalsFromSnapshot(items []*basketwindow.BasketSnapshot) []*UpliftProposal {
	out := []*UpliftProposal{}
	for _, item := range items {
		derived := NewUpliftProposal(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileUpliftProposal(item *UpliftProposal) string {
	return basketwindow.ClassifyBasketWindow(item.ProjectedExposure())
}
