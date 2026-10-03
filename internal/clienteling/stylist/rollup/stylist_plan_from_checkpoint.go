package rollup

import (
	lookbookweightedlookbookcheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/weightedlookbookcheckpoint"
)

func SummarizeLenientLookbookCheckpointsForPlan(items []*lookbookweightedlookbookcheckpoint.LenientLookbookCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveStylistPlansFromCheckpoint(items []*lookbookweightedlookbookcheckpoint.LenientLookbookCheckpoint) []*StylistPlan {
	out := []*StylistPlan{}
	for _, item := range items {
		derived := NewStylistPlan(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectStylistPlan(item *StylistPlan) string {
	return lookbookweightedlookbookcheckpoint.ClassifyLenientLookbookCheckpoint(item.EffectiveTotal())
}
