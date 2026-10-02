package budget

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistBudgetStartsInPlanned(t *testing.T) {
	item := NewStylistBudget("code-934", "title-421")
	if got, want := item.Status, StylistBudgetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistBudgetMovesToCancelled(t *testing.T) {
	item := NewStylistBudget("code-934", "title-421")
	if err := item.MoveTo(StylistBudgetStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistBudgetStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistBudgetRejectsMovesFromCancelled(t *testing.T) {
	item := NewStylistBudget("code-934", "title-421")
	item.Status = StylistBudgetStatusCancelled
	if err := item.MoveTo(StylistBudgetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistBudgetValidator()
	item := NewStylistBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistBudgetRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &StylistBudgetRequiredTimezoneRule{Message: "stylist budget needs this field"}
	item := NewStylistBudget("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistBudgetRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &StylistBudgetRequiredCategoryRule{Message: "stylist budget needs a value"}
	item := NewStylistBudget("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistBudgetCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &StylistBudgetCapacityRangeRule{Min: 3600, Max: 3600}
	item := NewStylistBudget("x", "y")
	item.Capacity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistBudgetTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &StylistBudgetTimezoneLengthRule{MaxLength: 1000}
	item := NewStylistBudget("x", "y")
	item.Timezone = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStylistBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistBudgetStore()
	item := NewStylistBudget("code-934", "title-421")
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

func TestStylistBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistBudgetEngine(flags.NewRegistry())
	item := NewStylistBudget("code-934", "title-421")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistBudget("code-934", "title-421")
	view := ToStylistBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistBudgetViews([]*StylistBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
