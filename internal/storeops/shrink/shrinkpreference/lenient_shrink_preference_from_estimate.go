package shrinkpreference

import (
	taskrule "github.com/hounddogai/protomap-test-golang/internal/storeops/task/rule"
)

func SummarizeTaskEstimatesForPreference(items []*taskrule.TaskEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveLenientShrinkPreferencesFromEstimate(items []*taskrule.TaskEstimate) []*LenientShrinkPreference {
	out := []*LenientShrinkPreference{}
	for _, item := range items {
		derived := NewLenientShrinkPreference(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveLenientShrinkPreference(item *LenientShrinkPreference) float64 {
	return taskrule.GlobalTaskRuleWeight(3, true)
}
