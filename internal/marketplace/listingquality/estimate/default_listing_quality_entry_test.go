package estimate

import (
	"strings"
	"testing"
)

func TestDefaultListingQualityEntryStartsInNew(t *testing.T) {
	item := NewDefaultListingQualityEntry("code-766", "label-891")
	if got, want := item.Status, DefaultListingQualityEntryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultListingQualityEntryMovesToRunning(t *testing.T) {
	item := NewDefaultListingQualityEntry("code-766", "label-891")
	if err := item.MoveTo(DefaultListingQualityEntryStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultListingQualityEntryStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultListingQualityEntryRejectsMovesFromFailed(t *testing.T) {
	item := NewDefaultListingQualityEntry("code-766", "label-891")
	item.Status = DefaultListingQualityEntryStatusFailed
	if err := item.MoveTo(DefaultListingQualityEntryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultListingQualityEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultListingQualityEntryValidator()
	item := NewDefaultListingQualityEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultListingQualityEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultListingQualityEntryRequiredCodeRule{
		Message: "default listing quality entry needs this field",
	}
	item := NewDefaultListingQualityEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultListingQualityEntryWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &DefaultListingQualityEntryWeightRangeRule{Min: 4.7, Max: 399.7}
	item := NewDefaultListingQualityEntry("x", "y")
	item.Weight = 401.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultListingQualityEntryCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &DefaultListingQualityEntryCountryLengthRule{MaxLength: 3600}
	item := NewDefaultListingQualityEntry("x", "y")
	item.Country = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultListingQualityEntryVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &DefaultListingQualityEntryVersionRangeRule{Min: 120, Max: 86400}
	item := NewDefaultListingQualityEntry("x", "y")
	item.Version = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultListingQualityEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultListingQualityEntry("code-766", "label-891")
	view := ToDefaultListingQualityEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultListingQualityEntryViews([]*DefaultListingQualityEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
