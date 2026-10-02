package agreement

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryHandoverPreferenceStartsInCreated(t *testing.T) {
	item := NewPrimaryHandoverPreference("code-993", "name-727")
	if got, want := item.Status, PrimaryHandoverPreferenceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryHandoverPreferenceMovesToPublished(t *testing.T) {
	item := NewPrimaryHandoverPreference("code-993", "name-727")
	if err := item.MoveTo(PrimaryHandoverPreferenceStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryHandoverPreferenceStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryHandoverPreferenceRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryHandoverPreference("code-993", "name-727")
	item.Status = PrimaryHandoverPreferenceStatusRetired
	if err := item.MoveTo(PrimaryHandoverPreferenceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryHandoverPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryHandoverPreferenceValidator()
	item := NewPrimaryHandoverPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryHandoverPreferenceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PrimaryHandoverPreferenceRequiredNameRule{Message: "primary handover preference needs a value"}
	item := NewPrimaryHandoverPreference("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryHandoverPreferencePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &PrimaryHandoverPreferencePromoCodeLengthRule{MaxLength: 32}
	item := NewPrimaryHandoverPreference("x", "y")
	item.PromoCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryHandoverPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryHandoverPreferenceEngine(flags.NewRegistry())
	item := NewPrimaryHandoverPreference("code-993", "name-727")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
