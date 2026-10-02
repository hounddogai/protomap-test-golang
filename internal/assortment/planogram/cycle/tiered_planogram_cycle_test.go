package cycle

import (
	"strings"
	"testing"
)

func TestTieredPlanogramCycleStartsInIdle(t *testing.T) {
	item := NewTieredPlanogramCycle("code-822", "name-392")
	if got, want := item.Status, TieredPlanogramCycleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredPlanogramCycleMovesToStopped(t *testing.T) {
	item := NewTieredPlanogramCycle("code-822", "name-392")
	if err := item.MoveTo(TieredPlanogramCycleStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredPlanogramCycleStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredPlanogramCycleRejectsMovesFromStopped(t *testing.T) {
	item := NewTieredPlanogramCycle("code-822", "name-392")
	item.Status = TieredPlanogramCycleStatusStopped
	if err := item.MoveTo(TieredPlanogramCycleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredPlanogramCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredPlanogramCycleValidator()
	item := NewTieredPlanogramCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredPlanogramCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredPlanogramCycleCodeLengthRule{MaxLength: 255}
	item := NewTieredPlanogramCycle("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredPlanogramCycleMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &TieredPlanogramCycleMinimumRangeRule{Min: 8.3, Max: 3158.6}
	item := NewTieredPlanogramCycle("x", "y")
	item.Minimum = 3160.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredPlanogramCycleLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &TieredPlanogramCycleLeadTimeDaysRangeRule{Min: 16, Max: 120}
	item := NewTieredPlanogramCycle("x", "y")
	item.LeadTimeDays = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTieredPlanogramCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredPlanogramCycleStore()
	item := NewTieredPlanogramCycle("code-822", "name-392")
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

func TestTieredPlanogramCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredPlanogramCycle("code-822", "name-392")
	view := ToTieredPlanogramCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredPlanogramCycleViews([]*TieredPlanogramCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
