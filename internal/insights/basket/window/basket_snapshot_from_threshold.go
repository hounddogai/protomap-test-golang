package window

import (
	attributionrule "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/rule"
)

func SummarizeAttributionThresholdsForSnapshot(items []*attributionrule.AttributionThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveBasketSnapshotsFromThreshold(items []*attributionrule.AttributionThreshold) []*BasketSnapshot {
	out := []*BasketSnapshot{}
	for _, item := range items {
		derived := NewBasketSnapshot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeBasketSnapshot(item *BasketSnapshot) float64 {
	return attributionrule.AttributionTargetWeight(8, true)
}
