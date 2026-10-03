package proposal

import (
	catalogfeedtemplate "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/template"
)

func SummarizeLenientCatalogFeedManifestsForProposal(items []*catalogfeedtemplate.LenientCatalogFeedManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveWeightedOnboardingProposalsFromManifest(items []*catalogfeedtemplate.LenientCatalogFeedManifest) []*WeightedOnboardingProposal {
	out := []*WeightedOnboardingProposal{}
	for _, item := range items {
		derived := NewWeightedOnboardingProposal(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyWeightedOnboardingProposal(item *WeightedOnboardingProposal) string {
	return catalogfeedtemplate.NormalizeGlobalCatalogFeedCheckpointCode(item.Code)
}
