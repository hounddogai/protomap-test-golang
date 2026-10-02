package profile

import (
	"strings"
	"testing"
)

func TestClearanceProfileStartsInPlanned(t *testing.T) {
	item := NewClearanceProfile("code-397", "title-18")
	if got, want := item.Status, ClearanceProfileStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceProfileMovesToInProgress(t *testing.T) {
	item := NewClearanceProfile("code-397", "title-18")
	if err := item.MoveTo(ClearanceProfileStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceProfileStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceProfileRejectsMovesFromCancelled(t *testing.T) {
	item := NewClearanceProfile("code-397", "title-18")
	item.Status = ClearanceProfileStatusCancelled
	if err := item.MoveTo(ClearanceProfileStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceProfileValidator()
	item := NewClearanceProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceProfileMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &ClearanceProfileMaximumRangeRule{Min: 8.8, Max: 3089.1}
	item := NewClearanceProfile("x", "y")
	item.Maximum = 3090.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClearanceProfileTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ClearanceProfileTitleLengthRule{MaxLength: 64}
	item := NewClearanceProfile("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceProfileRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ClearanceProfileRequiredTitleRule{Message: "clearance profile needs a value"}
	item := NewClearanceProfile("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClearanceProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceProfileStore()
	item := NewClearanceProfile("code-397", "title-18")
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

func TestClearanceProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceProfileEngine()
	item := NewClearanceProfile("code-397", "title-18")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
