package mapping

import (
	upliftproposal "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/proposal"
)

func SummarizeUpliftProposalsForVariance(items []*upliftproposal.UpliftProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveCohortVariancesFromProposal(items []*upliftproposal.UpliftProposal) []*CohortVariance {
	out := []*CohortVariance{}
	for _, item := range items {
		derived := NewCohortVariance(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleCohortVariance(item *CohortVariance) string {
	return upliftproposal.UpliftThresholdBucket(item.AdjustedValue())
}
