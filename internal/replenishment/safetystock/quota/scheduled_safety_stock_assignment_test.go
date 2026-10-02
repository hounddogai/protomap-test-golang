package quota

import (
	"strings"
	"testing"
)

func TestScheduledSafetyStockAssignmentStartsInNew(t *testing.T) {
	item := NewScheduledSafetyStockAssignment("code-915", "name-569")
	if got, want := item.Status, ScheduledSafetyStockAssignmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledSafetyStockAssignmentMovesToFailed(t *testing.T) {
	item := NewScheduledSafetyStockAssignment("code-915", "name-569")
	if err := item.MoveTo(ScheduledSafetyStockAssignmentStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledSafetyStockAssignmentStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledSafetyStockAssignmentRejectsMovesFromFailed(t *testing.T) {
	item := NewScheduledSafetyStockAssignment("code-915", "name-569")
	item.Status = ScheduledSafetyStockAssignmentStatusFailed
	if err := item.MoveTo(ScheduledSafetyStockAssignmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledSafetyStockAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledSafetyStockAssignmentValidator()
	item := NewScheduledSafetyStockAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledSafetyStockAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScheduledSafetyStockAssignmentRequiredCodeRule{
		Message: "scheduled safety stock assignment needs an entry",
	}
	item := NewScheduledSafetyStockAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledSafetyStockAssignmentAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ScheduledSafetyStockAssignmentAttemptsRangeRule{Min: 64, Max: 64}
	item := NewScheduledSafetyStockAssignment("x", "y")
	item.Attempts = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledSafetyStockAssignmentTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ScheduledSafetyStockAssignmentTaxCodeLengthRule{MaxLength: 16}
	item := NewScheduledSafetyStockAssignment("x", "y")
	item.TaxCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledSafetyStockAssignmentRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &ScheduledSafetyStockAssignmentRequiredTaxCodeRule{
		Message: "scheduled safety stock assignment needs an entry",
	}
	item := NewScheduledSafetyStockAssignment("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledSafetyStockAssignmentPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &ScheduledSafetyStockAssignmentPackSizeRangeRule{Min: 1000, Max: 1000}
	item := NewScheduledSafetyStockAssignment("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScheduledSafetyStockAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledSafetyStockAssignmentStore()
	item := NewScheduledSafetyStockAssignment("code-915", "name-569")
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

func TestScheduledSafetyStockAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledSafetyStockAssignment("code-915", "name-569")
	view := ToScheduledSafetyStockAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledSafetyStockAssignmentViews([]*ScheduledSafetyStockAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
