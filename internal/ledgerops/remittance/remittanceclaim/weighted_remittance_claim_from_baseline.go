package remittanceclaim

import (
	variancemanualvariancebaseline "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/manualvariancebaseline"
)

func SummarizeGlobalVarianceBaselinesForClaim(items []*variancemanualvariancebaseline.GlobalVarianceBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveWeightedRemittanceClaimsFromBaseline(items []*variancemanualvariancebaseline.GlobalVarianceBaseline) []*WeightedRemittanceClaim {
	out := []*WeightedRemittanceClaim{}
	for _, item := range items {
		derived := NewWeightedRemittanceClaim(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceWeightedRemittanceClaim(item *WeightedRemittanceClaim) string {
	return variancemanualvariancebaseline.ClassifyGlobalVarianceBaseline(item.ProjectedLoad())
}
