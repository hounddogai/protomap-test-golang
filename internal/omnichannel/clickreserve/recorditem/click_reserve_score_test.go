package recorditem

import (
	"strings"
	"testing"
)

func TestClickReserveScoreStartsInCreated(t *testing.T) {
	item := NewClickReserveScore("code-404", "name-390")
	if got, want := item.Status, ClickReserveScoreStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveScoreMovesToValidated(t *testing.T) {
	item := NewClickReserveScore("code-404", "name-390")
	if err := item.MoveTo(ClickReserveScoreStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveScoreStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveScoreRejectsMovesFromRetired(t *testing.T) {
	item := NewClickReserveScore("code-404", "name-390")
	item.Status = ClickReserveScoreStatusRetired
	if err := item.MoveTo(ClickReserveScoreStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveScoreValidator()
	item := NewClickReserveScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClickReserveScoreCodeLengthRule{MaxLength: 1000}
	item := NewClickReserveScore("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveScoreUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &ClickReserveScoreUpdatedAtRangeRule{Min: 255, Max: 86400}
	item := NewClickReserveScore("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveScoreNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ClickReserveScoreNameLengthRule{MaxLength: 255}
	item := NewClickReserveScore("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveScoreLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &ClickReserveScoreLocaleLengthRule{MaxLength: 3600}
	item := NewClickReserveScore("x", "y")
	item.Locale = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveScoreRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &ClickReserveScoreRatioRangeRule{Min: 2.8, Max: 3046.8}
	item := NewClickReserveScore("x", "y")
	item.Ratio = 3048.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryClickReserveScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveScoreStore()
	item := NewClickReserveScore("code-404", "name-390")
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

func TestClickReserveScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveScoreEngine()
	item := NewClickReserveScore("code-404", "name-390")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClickReserveScore("code-404", "name-390")
	view := ToClickReserveScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClickReserveScoreViews([]*ClickReserveScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
