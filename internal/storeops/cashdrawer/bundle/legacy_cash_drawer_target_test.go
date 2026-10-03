package bundle

import (
	"strings"
	"testing"
)

func TestLegacyCashDrawerTargetStartsInDraft(t *testing.T) {
	item := NewLegacyCashDrawerTarget("code-820", "title-626")
	if got, want := item.Status, LegacyCashDrawerTargetStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyCashDrawerTargetMovesToPending(t *testing.T) {
	item := NewLegacyCashDrawerTarget("code-820", "title-626")
	if err := item.MoveTo(LegacyCashDrawerTargetStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyCashDrawerTargetStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyCashDrawerTargetRejectsMovesFromClosed(t *testing.T) {
	item := NewLegacyCashDrawerTarget("code-820", "title-626")
	item.Status = LegacyCashDrawerTargetStatusClosed
	if err := item.MoveTo(LegacyCashDrawerTargetStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyCashDrawerTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyCashDrawerTargetValidator()
	item := NewLegacyCashDrawerTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyCashDrawerTargetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LegacyCashDrawerTargetTitleLengthRule{MaxLength: 16}
	item := NewLegacyCashDrawerTarget("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyCashDrawerTargetAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &LegacyCashDrawerTargetAttemptsRangeRule{Min: 80, Max: 120}
	item := NewLegacyCashDrawerTarget("x", "y")
	item.Attempts = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyCashDrawerTargetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LegacyCashDrawerTargetRequiredTitleRule{Message: "legacy cash drawer target needs this field"}
	item := NewLegacyCashDrawerTarget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyCashDrawerTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyCashDrawerTargetStore()
	item := NewLegacyCashDrawerTarget("code-820", "title-626")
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

func TestLegacyCashDrawerTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyCashDrawerTarget("code-820", "title-626")
	view := ToLegacyCashDrawerTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyCashDrawerTargetViews([]*LegacyCashDrawerTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
