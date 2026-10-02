package budget

import (
	commissionaudit "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/audit"
)

func SummarizeCommissionSegmentsForTemplate(items []*commissionaudit.CommissionSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DerivePayoutHoldTemplatesFromSegment(items []*commissionaudit.CommissionSegment) []*PayoutHoldTemplate {
	out := []*PayoutHoldTemplate{}
	for _, item := range items {
		derived := NewPayoutHoldTemplate(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolvePayoutHoldTemplate(item *PayoutHoldTemplate) string {
	return commissionaudit.NormalizeCommissionSegmentCode(item.Code)
}
