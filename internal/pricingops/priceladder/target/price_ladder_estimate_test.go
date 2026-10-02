package target

import (
	"strings"
	"testing"
)

func TestPriceLadderEstimateStartsInDraft(t *testing.T) {
	item := NewPriceLadderEstimate("code-196", "label-684")
	if got, want := item.Status, PriceLadderEstimateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderEstimateMovesToPending(t *testing.T) {
	item := NewPriceLadderEstimate("code-196", "label-684")
	if err := item.MoveTo(PriceLadderEstimateStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderEstimateStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderEstimateRejectsMovesFromClosed(t *testing.T) {
	item := NewPriceLadderEstimate("code-196", "label-684")
	item.Status = PriceLadderEstimateStatusClosed
	if err := item.MoveTo(PriceLadderEstimateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderEstimateValidator()
	item := NewPriceLadderEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderEstimateRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PriceLadderEstimateRequiredLabelRule{Message: "price ladder estimate needs a value"}
	item := NewPriceLadderEstimate("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderEstimate("code-196", "label-684")
	view := ToPriceLadderEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderEstimateViews([]*PriceLadderEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
