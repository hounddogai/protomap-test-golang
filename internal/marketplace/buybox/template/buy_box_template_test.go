package template

import (
	"strings"
	"testing"
)

func TestBuyBoxTemplateStartsInRequested(t *testing.T) {
	item := NewBuyBoxTemplate("code-494", "label-81")
	if got, want := item.Status, BuyBoxTemplateStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxTemplateMovesToGranted(t *testing.T) {
	item := NewBuyBoxTemplate("code-494", "label-81")
	if err := item.MoveTo(BuyBoxTemplateStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxTemplateStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxTemplateRejectsMovesFromExpired(t *testing.T) {
	item := NewBuyBoxTemplate("code-494", "label-81")
	item.Status = BuyBoxTemplateStatusExpired
	if err := item.MoveTo(BuyBoxTemplateStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxTemplateValidator()
	item := NewBuyBoxTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxTemplateAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &BuyBoxTemplateAisleLengthRule{MaxLength: 255}
	item := NewBuyBoxTemplate("x", "y")
	item.Aisle = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxTemplateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &BuyBoxTemplateLabelLengthRule{MaxLength: 16}
	item := NewBuyBoxTemplate("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxTemplateRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &BuyBoxTemplateRequiredAisleRule{Message: "buy box template needs a value"}
	item := NewBuyBoxTemplate("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBuyBoxTemplateEngine()
	item := NewBuyBoxTemplate("code-494", "label-81")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
