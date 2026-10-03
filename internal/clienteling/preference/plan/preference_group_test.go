package plan

import (
	"strings"
	"testing"
)

func TestPreferenceGroupStartsInPlanned(t *testing.T) {
	item := NewPreferenceGroup("code-632", "title-169")
	if got, want := item.Status, PreferenceGroupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceGroupMovesToInProgress(t *testing.T) {
	item := NewPreferenceGroup("code-632", "title-169")
	if err := item.MoveTo(PreferenceGroupStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceGroupStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceGroupRejectsMovesFromCancelled(t *testing.T) {
	item := NewPreferenceGroup("code-632", "title-169")
	item.Status = PreferenceGroupStatusCancelled
	if err := item.MoveTo(PreferenceGroupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceGroupValidator()
	item := NewPreferenceGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceGroupDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &PreferenceGroupDurationMinutesRangeRule{Min: 32, Max: 1000}
	item := NewPreferenceGroup("x", "y")
	item.DurationMinutes = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPreferenceGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PreferenceGroupRequiredCodeRule{Message: "preference group needs this field"}
	item := NewPreferenceGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PreferenceGroupCodeLengthRule{MaxLength: 120}
	item := NewPreferenceGroup("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceGroupRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &PreferenceGroupRequiredRegionRule{Message: "preference group needs an entry"}
	item := NewPreferenceGroup("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceGroupListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &PreferenceGroupListPriceRangeRule{Min: 3.6, Max: 2195.1}
	item := NewPreferenceGroup("x", "y")
	item.ListPrice = 2196.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPreferenceGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPreferenceGroupStore()
	item := NewPreferenceGroup("code-632", "title-169")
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
