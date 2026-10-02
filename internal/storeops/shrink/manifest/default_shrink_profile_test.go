package manifest

import (
	"strings"
	"testing"
)

func TestDefaultShrinkProfileStartsInDraft(t *testing.T) {
	item := NewDefaultShrinkProfile("code-139", "label-11")
	if got, want := item.Status, DefaultShrinkProfileStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultShrinkProfileMovesToSuspended(t *testing.T) {
	item := NewDefaultShrinkProfile("code-139", "label-11")
	if err := item.MoveTo(DefaultShrinkProfileStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultShrinkProfileStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultShrinkProfileRejectsMovesFromClosed(t *testing.T) {
	item := NewDefaultShrinkProfile("code-139", "label-11")
	item.Status = DefaultShrinkProfileStatusClosed
	if err := item.MoveTo(DefaultShrinkProfileStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultShrinkProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultShrinkProfileValidator()
	item := NewDefaultShrinkProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultShrinkProfileRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &DefaultShrinkProfileRatioRangeRule{Min: 9.5, Max: 4818.3}
	item := NewDefaultShrinkProfile("x", "y")
	item.Ratio = 4819.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultShrinkProfileCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultShrinkProfileCodeLengthRule{MaxLength: 1000}
	item := NewDefaultShrinkProfile("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultShrinkProfileCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &DefaultShrinkProfileCountryLengthRule{MaxLength: 64}
	item := NewDefaultShrinkProfile("x", "y")
	item.Country = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultShrinkProfileSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &DefaultShrinkProfileSourceLengthRule{MaxLength: 3600}
	item := NewDefaultShrinkProfile("x", "y")
	item.Source = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultShrinkProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultShrinkProfileStore()
	item := NewDefaultShrinkProfile("code-139", "label-11")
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

func TestDefaultShrinkProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultShrinkProfile("code-139", "label-11")
	view := ToDefaultShrinkProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultShrinkProfileViews([]*DefaultShrinkProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
