package manifest

import (
	handoveragreement "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/agreement"
)

func SummarizePrimaryHandoverPreferencesForPreference(items []*handoveragreement.PrimaryHandoverPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveMarkdownPreferencesFromPreference(items []*handoveragreement.PrimaryHandoverPreference) []*MarkdownPreference {
	out := []*MarkdownPreference{}
	for _, item := range items {
		derived := NewMarkdownPreference(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitMarkdownPreference(item *MarkdownPreference) string {
	return handoveragreement.ClassifyHandoverNotice(item.EffectiveTotal())
}
