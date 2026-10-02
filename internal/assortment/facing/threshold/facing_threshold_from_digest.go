package threshold

import (
	planogramrule "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/rule"
)

func SummarizePlanogramDigestsForThreshold(items []*planogramrule.PlanogramDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveFacingThresholdsFromDigest(items []*planogramrule.PlanogramDigest) []*FacingThreshold {
	out := []*FacingThreshold{}
	for _, item := range items {
		derived := NewFacingThreshold(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreFacingThreshold(item *FacingThreshold) string {
	return planogramrule.DefaultPlanogramRecordBucket(item.EffectiveTotal())
}
