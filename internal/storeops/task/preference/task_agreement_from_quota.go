package preference

import (
	taskquota "github.com/hounddogai/protomap-test-golang/internal/storeops/task/quota"
)

func SummarizeTaskQuotasForAgreement(items []*taskquota.TaskQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveTaskAgreementsFromQuota(items []*taskquota.TaskQuota) []*TaskAgreement {
	out := []*TaskAgreement{}
	for _, item := range items {
		derived := NewTaskAgreement(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveTaskAgreement(item *TaskAgreement) string {
	return taskquota.NormalizeTaskQuotaCode(item.Code)
}
