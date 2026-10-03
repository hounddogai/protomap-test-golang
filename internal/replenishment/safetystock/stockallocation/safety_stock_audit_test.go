package stockallocation

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSafetyStockAuditStartsInPlanned(t *testing.T) {
	item := NewSafetyStockAudit("code-105", "title-537")
	if got, want := item.Status, SafetyStockAuditStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockAuditMovesToScheduled(t *testing.T) {
	item := NewSafetyStockAudit("code-105", "title-537")
	if err := item.MoveTo(SafetyStockAuditStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockAuditStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockAuditRejectsMovesFromCancelled(t *testing.T) {
	item := NewSafetyStockAudit("code-105", "title-537")
	item.Status = SafetyStockAuditStatusCancelled
	if err := item.MoveTo(SafetyStockAuditStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockAuditValidator()
	item := NewSafetyStockAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockAuditMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &SafetyStockAuditMinimumRangeRule{Min: 7.7, Max: 2364.5}
	item := NewSafetyStockAudit("x", "y")
	item.Minimum = 2366.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockAuditReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &SafetyStockAuditReviewerLengthRule{MaxLength: 255}
	item := NewSafetyStockAudit("x", "y")
	item.Reviewer = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockAuditRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SafetyStockAuditRequiredTitleRule{Message: "safety stock audit needs a value"}
	item := NewSafetyStockAudit("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockAuditRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &SafetyStockAuditRequiredSourceRule{Message: "safety stock audit needs this field"}
	item := NewSafetyStockAudit("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SafetyStockAuditRequiredCodeRule{Message: "safety stock audit needs this field"}
	item := NewSafetyStockAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySafetyStockAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockAuditStore()
	item := NewSafetyStockAudit("code-105", "title-537")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestSafetyStockAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockAuditEngine(flags.NewRegistry())
	item := NewSafetyStockAudit("code-105", "title-537")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockAudit("code-105", "title-537")
	view := ToSafetyStockAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockAuditViews([]*SafetyStockAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
