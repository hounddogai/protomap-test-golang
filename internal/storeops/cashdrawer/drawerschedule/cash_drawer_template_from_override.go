package drawerschedule

import (
	cashdrawerentry "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/entry"
)

func SummarizeCashDrawerOverridesForTemplate(items []*cashdrawerentry.CashDrawerOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveCashDrawerTemplatesFromOverride(items []*cashdrawerentry.CashDrawerOverride) []*CashDrawerTemplate {
	out := []*CashDrawerTemplate{}
	for _, item := range items {
		derived := NewCashDrawerTemplate(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeCashDrawerTemplate(item *CashDrawerTemplate) string {
	return cashdrawerentry.CashDrawerEntryBucket(item.ProjectedValue())
}
