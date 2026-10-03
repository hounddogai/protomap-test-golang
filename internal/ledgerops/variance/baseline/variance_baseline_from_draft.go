package baseline

import (
	remittancetier "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/tier"
)

func SummarizeRemittanceDraftsForBaseline(items []*remittancetier.RemittanceDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveVarianceBaselinesFromDraft(items []*remittancetier.RemittanceDraft) []*VarianceBaseline {
	out := []*VarianceBaseline{}
	for _, item := range items {
		derived := NewVarianceBaseline(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveVarianceBaseline(item *VarianceBaseline) string {
	return remittancetier.RemittanceDraftBucket(item.WeightedTotal())
}
