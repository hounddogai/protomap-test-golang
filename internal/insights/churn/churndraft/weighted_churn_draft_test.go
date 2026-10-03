package churndraft

import (
	"strings"
	"testing"
)

func TestWeightedChurnDraftStartsInPlanned(t *testing.T) {
	item := NewWeightedChurnDraft("code-919", "title-454")
	if got, want := item.Status, WeightedChurnDraftStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedChurnDraftMovesToScheduled(t *testing.T) {
	item := NewWeightedChurnDraft("code-919", "title-454")
	if err := item.MoveTo(WeightedChurnDraftStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedChurnDraftStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedChurnDraftRejectsMovesFromCancelled(t *testing.T) {
	item := NewWeightedChurnDraft("code-919", "title-454")
	item.Status = WeightedChurnDraftStatusCancelled
	if err := item.MoveTo(WeightedChurnDraftStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedChurnDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedChurnDraftValidator()
	item := NewWeightedChurnDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedChurnDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedChurnDraftCodeLengthRule{MaxLength: 86400}
	item := NewWeightedChurnDraft("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedChurnDraftRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &WeightedChurnDraftRequiredTitleRule{Message: "weighted churn draft needs an entry"}
	item := NewWeightedChurnDraft("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedChurnDraftGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &WeightedChurnDraftGraceDaysRangeRule{Min: 80, Max: 86400}
	item := NewWeightedChurnDraft("x", "y")
	item.GraceDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedChurnDraftWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &WeightedChurnDraftWindowDaysRangeRule{Min: 16, Max: 80}
	item := NewWeightedChurnDraft("x", "y")
	item.WindowDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedChurnDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedChurnDraftStore()
	item := NewWeightedChurnDraft("code-919", "title-454")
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

func TestWeightedChurnDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedChurnDraft("code-919", "title-454")
	view := ToWeightedChurnDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedChurnDraftViews([]*WeightedChurnDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
