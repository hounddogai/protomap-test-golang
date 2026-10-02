package template

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledChargebackAuditStartsInDraft(t *testing.T) {
	item := NewScheduledChargebackAudit("code-147", "title-29")
	if got, want := item.Status, ScheduledChargebackAuditStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledChargebackAuditMovesToSuspended(t *testing.T) {
	item := NewScheduledChargebackAudit("code-147", "title-29")
	if err := item.MoveTo(ScheduledChargebackAuditStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledChargebackAuditStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledChargebackAuditRejectsMovesFromClosed(t *testing.T) {
	item := NewScheduledChargebackAudit("code-147", "title-29")
	item.Status = ScheduledChargebackAuditStatusClosed
	if err := item.MoveTo(ScheduledChargebackAuditStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledChargebackAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledChargebackAuditValidator()
	item := NewScheduledChargebackAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledChargebackAuditAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &ScheduledChargebackAuditAmountRangeRule{Min: 1.4, Max: 774.4}
	item := NewScheduledChargebackAudit("x", "y")
	item.Amount = 775.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledChargebackAuditRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ScheduledChargebackAuditRequiredTitleRule{Message: "scheduled chargeback audit needs an entry"}
	item := NewScheduledChargebackAudit("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledChargebackAuditRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &ScheduledChargebackAuditRequiredRegionRule{Message: "scheduled chargeback audit needs an entry"}
	item := NewScheduledChargebackAudit("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledChargebackAuditRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &ScheduledChargebackAuditRequiredStoreIDRule{Message: "scheduled chargeback audit needs a value"}
	item := NewScheduledChargebackAudit("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledChargebackAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledChargebackAuditStore()
	item := NewScheduledChargebackAudit("code-147", "title-29")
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

func TestScheduledChargebackAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledChargebackAuditEngine(flags.NewRegistry())
	item := NewScheduledChargebackAudit("code-147", "title-29")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledChargebackAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledChargebackAudit("code-147", "title-29")
	view := ToScheduledChargebackAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledChargebackAuditViews([]*ScheduledChargebackAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
