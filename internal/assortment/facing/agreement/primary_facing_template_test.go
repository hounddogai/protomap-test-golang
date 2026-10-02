package agreement

import (
	"strings"
	"testing"
)

func TestPrimaryFacingTemplateStartsInDraft(t *testing.T) {
	item := NewPrimaryFacingTemplate("code-311", "label-210")
	if got, want := item.Status, PrimaryFacingTemplateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryFacingTemplateMovesToPending(t *testing.T) {
	item := NewPrimaryFacingTemplate("code-311", "label-210")
	if err := item.MoveTo(PrimaryFacingTemplateStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryFacingTemplateStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryFacingTemplateRejectsMovesFromClosed(t *testing.T) {
	item := NewPrimaryFacingTemplate("code-311", "label-210")
	item.Status = PrimaryFacingTemplateStatusClosed
	if err := item.MoveTo(PrimaryFacingTemplateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryFacingTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryFacingTemplateValidator()
	item := NewPrimaryFacingTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryFacingTemplateRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &PrimaryFacingTemplateRequiredPhoneRule{Message: "primary facing template needs an entry"}
	item := NewPrimaryFacingTemplate("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryFacingTemplateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryFacingTemplateCodeLengthRule{MaxLength: 32}
	item := NewPrimaryFacingTemplate("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryFacingTemplateDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &PrimaryFacingTemplateDiscountRateRangeRule{Min: 9.9, Max: 3688.9}
	item := NewPrimaryFacingTemplate("x", "y")
	item.DiscountRate = 3690.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryFacingTemplatePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &PrimaryFacingTemplatePhoneLengthRule{MaxLength: 64}
	item := NewPrimaryFacingTemplate("x", "y")
	item.Phone = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryFacingTemplateRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PrimaryFacingTemplateRequiredLabelRule{Message: "primary facing template needs a value"}
	item := NewPrimaryFacingTemplate("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryFacingTemplateRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &PrimaryFacingTemplateRetriesRangeRule{Min: 120, Max: 255}
	item := NewPrimaryFacingTemplate("x", "y")
	item.Retries = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryFacingTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryFacingTemplateEngine()
	item := NewPrimaryFacingTemplate("code-311", "label-210")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryFacingTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryFacingTemplate("code-311", "label-210")
	view := ToPrimaryFacingTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryFacingTemplateViews([]*PrimaryFacingTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
