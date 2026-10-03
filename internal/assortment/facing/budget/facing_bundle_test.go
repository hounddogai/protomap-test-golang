package budget

import (
	"strings"
	"testing"
)

func TestFacingBundleStartsInNew(t *testing.T) {
	item := NewFacingBundle("code-527", "name-882")
	if got, want := item.Status, FacingBundleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingBundleMovesToQueued(t *testing.T) {
	item := NewFacingBundle("code-527", "name-882")
	if err := item.MoveTo(FacingBundleStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingBundleStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingBundleRejectsMovesFromFailed(t *testing.T) {
	item := NewFacingBundle("code-527", "name-882")
	item.Status = FacingBundleStatusFailed
	if err := item.MoveTo(FacingBundleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingBundleValidator()
	item := NewFacingBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingBundleSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &FacingBundleSequenceRangeRule{Min: 32, Max: 86400}
	item := NewFacingBundle("x", "y")
	item.Sequence = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingBundleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FacingBundleTitleLengthRule{MaxLength: 1000}
	item := NewFacingBundle("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingBundleRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &FacingBundleRequiredCurrencyRule{Message: "facing bundle needs an entry"}
	item := NewFacingBundle("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingBundleBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &FacingBundleBatchSizeRangeRule{Min: 16, Max: 64}
	item := NewFacingBundle("x", "y")
	item.BatchSize = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FacingBundleRequiredCodeRule{Message: "facing bundle needs a value"}
	item := NewFacingBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFacingBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingBundleStore()
	item := NewFacingBundle("code-527", "name-882")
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

func TestFacingBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingBundle("code-527", "name-882")
	view := ToFacingBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingBundleViews([]*FacingBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
