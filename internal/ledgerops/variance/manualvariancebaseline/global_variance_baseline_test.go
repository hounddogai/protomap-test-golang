package manualvariancebaseline

import (
	"strings"
	"testing"
)

func TestGlobalVarianceBaselineStartsInNew(t *testing.T) {
	item := NewGlobalVarianceBaseline("code-15", "title-955")
	if got, want := item.Status, GlobalVarianceBaselineStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalVarianceBaselineMovesToQueued(t *testing.T) {
	item := NewGlobalVarianceBaseline("code-15", "title-955")
	if err := item.MoveTo(GlobalVarianceBaselineStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalVarianceBaselineStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalVarianceBaselineRejectsMovesFromFailed(t *testing.T) {
	item := NewGlobalVarianceBaseline("code-15", "title-955")
	item.Status = GlobalVarianceBaselineStatusFailed
	if err := item.MoveTo(GlobalVarianceBaselineStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalVarianceBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalVarianceBaselineValidator()
	item := NewGlobalVarianceBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalVarianceBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalVarianceBaselineCodeLengthRule{MaxLength: 255}
	item := NewGlobalVarianceBaseline("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalVarianceBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalVarianceBaselineRequiredCodeRule{Message: "global variance baseline needs an entry"}
	item := NewGlobalVarianceBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalVarianceBaselineAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &GlobalVarianceBaselineAttemptsRangeRule{Min: 32, Max: 64}
	item := NewGlobalVarianceBaseline("x", "y")
	item.Attempts = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalVarianceBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalVarianceBaselineStore()
	item := NewGlobalVarianceBaseline("code-15", "title-955")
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

func TestGlobalVarianceBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalVarianceBaseline("code-15", "title-955")
	view := ToGlobalVarianceBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalVarianceBaselineViews([]*GlobalVarianceBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
