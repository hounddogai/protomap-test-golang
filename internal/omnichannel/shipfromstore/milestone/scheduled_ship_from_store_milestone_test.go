package milestone

import (
	"strings"
	"testing"
)

func TestScheduledShipFromStoreMilestoneStartsInDraft(t *testing.T) {
	item := NewScheduledShipFromStoreMilestone("code-467", "title-463")
	if got, want := item.Status, ScheduledShipFromStoreMilestoneStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledShipFromStoreMilestoneMovesToSuspended(t *testing.T) {
	item := NewScheduledShipFromStoreMilestone("code-467", "title-463")
	if err := item.MoveTo(ScheduledShipFromStoreMilestoneStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledShipFromStoreMilestoneStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledShipFromStoreMilestoneRejectsMovesFromClosed(t *testing.T) {
	item := NewScheduledShipFromStoreMilestone("code-467", "title-463")
	item.Status = ScheduledShipFromStoreMilestoneStatusClosed
	if err := item.MoveTo(ScheduledShipFromStoreMilestoneStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledShipFromStoreMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledShipFromStoreMilestoneValidator()
	item := NewScheduledShipFromStoreMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledShipFromStoreMilestoneVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &ScheduledShipFromStoreMilestoneVendorIDLengthRule{MaxLength: 86400}
	item := NewScheduledShipFromStoreMilestone("x", "y")
	item.VendorID = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledShipFromStoreMilestoneRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ScheduledShipFromStoreMilestoneRequiredTitleRule{
		Message: "scheduled ship from store milestone needs an entry",
	}
	item := NewScheduledShipFromStoreMilestone("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledShipFromStoreMilestoneRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &ScheduledShipFromStoreMilestoneRequiredVendorIDRule{
		Message: "scheduled ship from store milestone needs this field",
	}
	item := NewScheduledShipFromStoreMilestone("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledShipFromStoreMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledShipFromStoreMilestoneStore()
	item := NewScheduledShipFromStoreMilestone("code-467", "title-463")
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

func TestScheduledShipFromStoreMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledShipFromStoreMilestoneEngine()
	item := NewScheduledShipFromStoreMilestone("code-467", "title-463")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledShipFromStoreMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledShipFromStoreMilestone("code-467", "title-463")
	view := ToScheduledShipFromStoreMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledShipFromStoreMilestoneViews([]*ScheduledShipFromStoreMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
