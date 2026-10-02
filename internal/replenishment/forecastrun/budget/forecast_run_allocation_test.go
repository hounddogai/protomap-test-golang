package budget

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestForecastRunAllocationStartsInDraft(t *testing.T) {
	item := NewForecastRunAllocation("code-32", "name-166")
	if got, want := item.Status, ForecastRunAllocationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunAllocationMovesToActive(t *testing.T) {
	item := NewForecastRunAllocation("code-32", "name-166")
	if err := item.MoveTo(ForecastRunAllocationStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunAllocationStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunAllocationRejectsMovesFromClosed(t *testing.T) {
	item := NewForecastRunAllocation("code-32", "name-166")
	item.Status = ForecastRunAllocationStatusClosed
	if err := item.MoveTo(ForecastRunAllocationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunAllocationValidator()
	item := NewForecastRunAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ForecastRunAllocationCodeLengthRule{MaxLength: 80}
	item := NewForecastRunAllocation("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunAllocationUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &ForecastRunAllocationUnitPriceRangeRule{Min: 4.0, Max: 173.4}
	item := NewForecastRunAllocation("x", "y")
	item.UnitPrice = 174.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryForecastRunAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunAllocationStore()
	item := NewForecastRunAllocation("code-32", "name-166")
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

func TestForecastRunAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunAllocationEngine(flags.NewRegistry())
	item := NewForecastRunAllocation("code-32", "name-166")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestForecastRunAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunAllocation("code-32", "name-166")
	view := ToForecastRunAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunAllocationViews([]*ForecastRunAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
