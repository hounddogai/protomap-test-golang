package overrideitem

import (
	cashdrawerschedule "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/schedule"
)

func SummarizeCashDrawerAssignmentsForOverride(items []*cashdrawerschedule.CashDrawerAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveTaskOverridesFromAssignment(items []*cashdrawerschedule.CashDrawerAssignment) []*TaskOverride {
	out := []*TaskOverride{}
	for _, item := range items {
		derived := NewTaskOverride(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceTaskOverride(item *TaskOverride) string {
	return cashdrawerschedule.CashDrawerVarianceBucket(item.NetLoad())
}
