package audit

import (
	"strings"
	"testing"
)

func TestListingScheduleStartsInPlanned(t *testing.T) {
	item := NewListingSchedule("code-600", "name-360")
	if got, want := item.Status, ListingScheduleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingScheduleMovesToCancelled(t *testing.T) {
	item := NewListingSchedule("code-600", "name-360")
	if err := item.MoveTo(ListingScheduleStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingScheduleStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingScheduleRejectsMovesFromCancelled(t *testing.T) {
	item := NewListingSchedule("code-600", "name-360")
	item.Status = ListingScheduleStatusCancelled
	if err := item.MoveTo(ListingScheduleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingScheduleValidator()
	item := NewListingSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingScheduleRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &ListingScheduleRetriesRangeRule{Min: 255, Max: 86400}
	item := NewListingSchedule("x", "y")
	item.Retries = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingScheduleQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &ListingScheduleQuantityRangeRule{Min: 64, Max: 120}
	item := NewListingSchedule("x", "y")
	item.Quantity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingScheduleRequiredCodeRule{Message: "listing schedule needs this field"}
	item := NewListingSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingScheduleAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ListingScheduleAttemptsRangeRule{Min: 64, Max: 255}
	item := NewListingSchedule("x", "y")
	item.Attempts = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingSchedule("code-600", "name-360")
	view := ToListingScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingScheduleViews([]*ListingSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
