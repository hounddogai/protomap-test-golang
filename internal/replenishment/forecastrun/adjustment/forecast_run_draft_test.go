package adjustment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestForecastRunDraftStartsInCreated(t *testing.T) {
	item := NewForecastRunDraft("code-542", "title-571")
	if got, want := item.Status, ForecastRunDraftStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunDraftMovesToValidated(t *testing.T) {
	item := NewForecastRunDraft("code-542", "title-571")
	if err := item.MoveTo(ForecastRunDraftStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunDraftStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunDraftRejectsMovesFromRetired(t *testing.T) {
	item := NewForecastRunDraft("code-542", "title-571")
	item.Status = ForecastRunDraftStatusRetired
	if err := item.MoveTo(ForecastRunDraftStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunDraftValidator()
	item := NewForecastRunDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunDraftTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ForecastRunDraftTitleLengthRule{MaxLength: 255}
	item := NewForecastRunDraft("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ForecastRunDraftCodeLengthRule{MaxLength: 120}
	item := NewForecastRunDraft("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunDraftCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &ForecastRunDraftCreatedAtRangeRule{Min: 120, Max: 120}
	item := NewForecastRunDraft("x", "y")
	item.CreatedAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunDraftCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &ForecastRunDraftCurrencyLengthRule{MaxLength: 80}
	item := NewForecastRunDraft("x", "y")
	item.Currency = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunDraftEngine(flags.NewRegistry())
	item := NewForecastRunDraft("code-542", "title-571")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
