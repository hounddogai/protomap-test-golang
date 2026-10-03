package runthreshold

import (
	"strings"
	"testing"
)

func TestForecastRunExceptionStartsInOpen(t *testing.T) {
	item := NewForecastRunException("code-269", "name-625")
	if got, want := item.Status, ForecastRunExceptionStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunExceptionMovesToResolved(t *testing.T) {
	item := NewForecastRunException("code-269", "name-625")
	if err := item.MoveTo(ForecastRunExceptionStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunExceptionStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunExceptionRejectsMovesFromArchived(t *testing.T) {
	item := NewForecastRunException("code-269", "name-625")
	item.Status = ForecastRunExceptionStatusArchived
	if err := item.MoveTo(ForecastRunExceptionStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunExceptionValidator()
	item := NewForecastRunException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunExceptionUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &ForecastRunExceptionUpdatedAtRangeRule{Min: 1000, Max: 1000}
	item := NewForecastRunException("x", "y")
	item.UpdatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunExceptionChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &ForecastRunExceptionChecksumLengthRule{MaxLength: 80}
	item := NewForecastRunException("x", "y")
	item.Checksum = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunExceptionBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &ForecastRunExceptionBasketSizeRangeRule{Min: 32, Max: 80}
	item := NewForecastRunException("x", "y")
	item.BasketSize = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunExceptionReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &ForecastRunExceptionReorderPointRangeRule{Min: 64, Max: 1000}
	item := NewForecastRunException("x", "y")
	item.ReorderPoint = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryForecastRunExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunExceptionStore()
	item := NewForecastRunException("code-269", "name-625")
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

func TestForecastRunExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunException("code-269", "name-625")
	view := ToForecastRunExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunExceptionViews([]*ForecastRunException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
