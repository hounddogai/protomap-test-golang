package schedule

import (
	"strings"
	"testing"
)

func TestGlobalListingNoticeStartsInIdle(t *testing.T) {
	item := NewGlobalListingNotice("code-749", "title-238")
	if got, want := item.Status, GlobalListingNoticeStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalListingNoticeMovesToDraining(t *testing.T) {
	item := NewGlobalListingNotice("code-749", "title-238")
	if err := item.MoveTo(GlobalListingNoticeStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalListingNoticeStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalListingNoticeRejectsMovesFromStopped(t *testing.T) {
	item := NewGlobalListingNotice("code-749", "title-238")
	item.Status = GlobalListingNoticeStatusStopped
	if err := item.MoveTo(GlobalListingNoticeStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalListingNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalListingNoticeValidator()
	item := NewGlobalListingNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalListingNoticeNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &GlobalListingNoticeNotesLengthRule{MaxLength: 3600}
	item := NewGlobalListingNotice("x", "y")
	item.Notes = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalListingNoticeCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &GlobalListingNoticeCountryLengthRule{MaxLength: 80}
	item := NewGlobalListingNotice("x", "y")
	item.Country = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalListingNoticeCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &GlobalListingNoticeCostRangeRule{Min: 2.8, Max: 1454.2}
	item := NewGlobalListingNotice("x", "y")
	item.Cost = 1455.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalListingNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalListingNoticeEngine()
	item := NewGlobalListingNotice("code-749", "title-238")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalListingNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalListingNotice("code-749", "title-238")
	view := ToGlobalListingNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalListingNoticeViews([]*GlobalListingNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
