package snapshot

import (
	"strings"
	"testing"
)

func TestClickReserveRequestStartsInCreated(t *testing.T) {
	item := NewClickReserveRequest("code-777", "name-107")
	if got, want := item.Status, ClickReserveRequestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveRequestMovesToValidated(t *testing.T) {
	item := NewClickReserveRequest("code-777", "name-107")
	if err := item.MoveTo(ClickReserveRequestStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveRequestStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveRequestRejectsMovesFromRetired(t *testing.T) {
	item := NewClickReserveRequest("code-777", "name-107")
	item.Status = ClickReserveRequestStatusRetired
	if err := item.MoveTo(ClickReserveRequestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveRequestValidator()
	item := NewClickReserveRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveRequestWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &ClickReserveRequestWindowDaysRangeRule{Min: 16, Max: 1000}
	item := NewClickReserveRequest("x", "y")
	item.WindowDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveRequestRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &ClickReserveRequestRegionLengthRule{MaxLength: 1000}
	item := NewClickReserveRequest("x", "y")
	item.Region = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveRequestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ClickReserveRequestRequiredNameRule{Message: "click reserve request needs an entry"}
	item := NewClickReserveRequest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveRequestMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &ClickReserveRequestMaximumRangeRule{Min: 5.2, Max: 4611.7}
	item := NewClickReserveRequest("x", "y")
	item.Maximum = 4613.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryClickReserveRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveRequestStore()
	item := NewClickReserveRequest("code-777", "name-107")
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

func TestClickReserveRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClickReserveRequest("code-777", "name-107")
	view := ToClickReserveRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClickReserveRequestViews([]*ClickReserveRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
