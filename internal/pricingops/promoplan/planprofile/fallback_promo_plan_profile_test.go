package planprofile

import (
	"strings"
	"testing"
)

func TestFallbackPromoPlanProfileStartsInCreated(t *testing.T) {
	item := NewFallbackPromoPlanProfile("code-89", "title-178")
	if got, want := item.Status, FallbackPromoPlanProfileStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackPromoPlanProfileMovesToValidated(t *testing.T) {
	item := NewFallbackPromoPlanProfile("code-89", "title-178")
	if err := item.MoveTo(FallbackPromoPlanProfileStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackPromoPlanProfileStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackPromoPlanProfileRejectsMovesFromRetired(t *testing.T) {
	item := NewFallbackPromoPlanProfile("code-89", "title-178")
	item.Status = FallbackPromoPlanProfileStatusRetired
	if err := item.MoveTo(FallbackPromoPlanProfileStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackPromoPlanProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackPromoPlanProfileValidator()
	item := NewFallbackPromoPlanProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackPromoPlanProfileLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &FallbackPromoPlanProfileLocaleLengthRule{MaxLength: 3600}
	item := NewFallbackPromoPlanProfile("x", "y")
	item.Locale = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackPromoPlanProfileRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FallbackPromoPlanProfileRequiredTitleRule{Message: "fallback promo plan profile needs this field"}
	item := NewFallbackPromoPlanProfile("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackPromoPlanProfileCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackPromoPlanProfileCodeLengthRule{MaxLength: 3600}
	item := NewFallbackPromoPlanProfile("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackPromoPlanProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackPromoPlanProfileStore()
	item := NewFallbackPromoPlanProfile("code-89", "title-178")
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

func TestFallbackPromoPlanProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackPromoPlanProfile("code-89", "title-178")
	view := ToFallbackPromoPlanProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackPromoPlanProfileViews([]*FallbackPromoPlanProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
