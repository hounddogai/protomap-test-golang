package quota

import (
	shrinkagreement "github.com/hounddogai/protomap-test-golang/internal/storeops/shrink/agreement"
)

func SummarizeTieredShrinkAgreementsForOverride(items []*shrinkagreement.TieredShrinkAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveHandoverOverridesFromAgreement(items []*shrinkagreement.TieredShrinkAgreement) []*HandoverOverride {
	out := []*HandoverOverride{}
	for _, item := range items {
		derived := NewHandoverOverride(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleHandoverOverride(item *HandoverOverride) string {
	return shrinkagreement.ClassifyShrinkSlot(item.ProjectedTotal())
}
