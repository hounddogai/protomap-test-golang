package checkpoint

import (
	stylistexception "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/exception"
)

func SummarizeCappedStylistWindowsForTemplate(items []*stylistexception.CappedStylistWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveLenientLookbookTemplatesFromWindow(items []*stylistexception.CappedStylistWindow) []*LenientLookbookTemplate {
	out := []*LenientLookbookTemplate{}
	for _, item := range items {
		derived := NewLenientLookbookTemplate(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreLenientLookbookTemplate(item *LenientLookbookTemplate) string {
	return stylistexception.NormalizeStylistCheckpointCode(item.Code)
}
