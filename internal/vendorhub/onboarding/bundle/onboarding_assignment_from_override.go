package bundle

import (
	catalogfeedfeedprofile "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/feedprofile"
)

func SummarizeRollingCatalogFeedOverridesForAssignment(items []*catalogfeedfeedprofile.RollingCatalogFeedOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveOnboardingAssignmentsFromOverride(items []*catalogfeedfeedprofile.RollingCatalogFeedOverride) []*OnboardingAssignment {
	out := []*OnboardingAssignment{}
	for _, item := range items {
		derived := NewOnboardingAssignment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyOnboardingAssignment(item *OnboardingAssignment) float64 {
	return catalogfeedfeedprofile.RollingCatalogFeedOverrideWeight(4, true)
}
