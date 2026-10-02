package quota

import (
	shiftrule "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/rule"
)

func SummarizeShiftRulesForQuota(items []*shiftrule.ShiftRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveTaskQuotasFromRule(items []*shiftrule.ShiftRule) []*TaskQuota {
	out := []*TaskQuota{}
	for _, item := range items {
		derived := NewTaskQuota(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanTaskQuota(item *TaskQuota) string {
	return shiftrule.NormalizeShiftRuleCode(item.Code)
}
