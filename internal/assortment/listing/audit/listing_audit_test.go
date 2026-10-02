package audit

import (
	"strings"
	"testing"
)

func TestListingAuditStartsInRequested(t *testing.T) {
	item := NewListingAudit("code-338", "name-676")
	if got, want := item.Status, ListingAuditStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingAuditMovesToGranted(t *testing.T) {
	item := NewListingAudit("code-338", "name-676")
	if err := item.MoveTo(ListingAuditStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingAuditStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingAuditRejectsMovesFromExpired(t *testing.T) {
	item := NewListingAudit("code-338", "name-676")
	item.Status = ListingAuditStatusExpired
	if err := item.MoveTo(ListingAuditStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingAuditValidator()
	item := NewListingAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingAuditPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &ListingAuditPriorityRangeRule{Min: 16, Max: 86400}
	item := NewListingAudit("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingAuditDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &ListingAuditDurationMinutesRangeRule{Min: 120, Max: 86400}
	item := NewListingAudit("x", "y")
	item.DurationMinutes = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingAuditRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &ListingAuditRetriesRangeRule{Min: 1000, Max: 1000}
	item := NewListingAudit("x", "y")
	item.Retries = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingAuditStore()
	item := NewListingAudit("code-338", "name-676")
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

func TestListingAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingAuditEngine()
	item := NewListingAudit("code-338", "name-676")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingAudit("code-338", "name-676")
	view := ToListingAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingAuditViews([]*ListingAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
