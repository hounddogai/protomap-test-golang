package review

import (
	scorecardagreement "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/agreement"
)

func SummarizeScorecardAgreementsForBudget(items []*scorecardagreement.ScorecardAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePrimaryChargebackBudgetsFromAgreement(items []*scorecardagreement.ScorecardAgreement) []*PrimaryChargebackBudget {
	out := []*PrimaryChargebackBudget{}
	for _, item := range items {
		derived := NewPrimaryChargebackBudget(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergePrimaryChargebackBudget(item *PrimaryChargebackBudget) float64 {
	return scorecardagreement.ScorecardAgreementWeight(5, true)
}
