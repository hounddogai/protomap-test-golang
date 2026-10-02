package variance

import (
	catalogfeedprofile "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/profile"
)

func SummarizeCappedCatalogFeedExceptionsForSlot(items []*catalogfeedprofile.CappedCatalogFeedException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DerivePrimaryOnboardingSlotsFromException(items []*catalogfeedprofile.CappedCatalogFeedException) []*PrimaryOnboardingSlot {
	out := []*PrimaryOnboardingSlot{}
	for _, item := range items {
		derived := NewPrimaryOnboardingSlot(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignPrimaryOnboardingSlot(item *PrimaryOnboardingSlot) string {
	return catalogfeedprofile.ClassifyScheduledCatalogFeedProposal(item.EffectiveLoad())
}
