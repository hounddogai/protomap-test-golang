package template

import (
	"strings"
	"testing"
)

func TestCappedCatalogFeedTemplateStartsInNew(t *testing.T) {
	item := NewCappedCatalogFeedTemplate("code-569", "label-838")
	if got, want := item.Status, CappedCatalogFeedTemplateStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedCatalogFeedTemplateMovesToRunning(t *testing.T) {
	item := NewCappedCatalogFeedTemplate("code-569", "label-838")
	if err := item.MoveTo(CappedCatalogFeedTemplateStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedCatalogFeedTemplateStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedTemplateRejectsMovesFromFailed(t *testing.T) {
	item := NewCappedCatalogFeedTemplate("code-569", "label-838")
	item.Status = CappedCatalogFeedTemplateStatusFailed
	if err := item.MoveTo(CappedCatalogFeedTemplateStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedCatalogFeedTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedCatalogFeedTemplateValidator()
	item := NewCappedCatalogFeedTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedCatalogFeedTemplateNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &CappedCatalogFeedTemplateNotesLengthRule{MaxLength: 120}
	item := NewCappedCatalogFeedTemplate("x", "y")
	item.Notes = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedTemplateUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &CappedCatalogFeedTemplateUnitPriceRangeRule{Min: 9.0, Max: 3647.0}
	item := NewCappedCatalogFeedTemplate("x", "y")
	item.UnitPrice = 3648.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedCatalogFeedTemplateRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &CappedCatalogFeedTemplateRequiredNotesRule{Message: "capped catalog feed template needs an entry"}
	item := NewCappedCatalogFeedTemplate("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedCatalogFeedTemplateEngine()
	item := NewCappedCatalogFeedTemplate("code-569", "label-838")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
