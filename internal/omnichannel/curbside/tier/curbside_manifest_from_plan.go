package tier

import (
	endlessaisleschedule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/schedule"
)

func SummarizeEndlessAislePlansForManifest(items []*endlessaisleschedule.EndlessAislePlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveCurbsideManifestsFromPlan(items []*endlessaisleschedule.EndlessAislePlan) []*CurbsideManifest {
	out := []*CurbsideManifest{}
	for _, item := range items {
		derived := NewCurbsideManifest(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectCurbsideManifest(item *CurbsideManifest) string {
	return endlessaisleschedule.NormalizeEndlessAislePlanCode(item.Code)
}
