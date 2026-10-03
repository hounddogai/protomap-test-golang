package proposal

import (
	allocationexception "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/exception"
)

func SummarizeLenientAllocationBudgetsForProposal(items []*allocationexception.LenientAllocationBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveSeasonalDemandProposalsFromBudget(items []*allocationexception.LenientAllocationBudget) []*SeasonalDemandProposal {
	out := []*SeasonalDemandProposal{}
	for _, item := range items {
		derived := NewSeasonalDemandProposal(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankSeasonalDemandProposal(item *SeasonalDemandProposal) string {
	return allocationexception.NormalizeBatchedAllocationManifestCode(item.Code)
}
