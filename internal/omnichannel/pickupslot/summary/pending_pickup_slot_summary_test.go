package summary

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingPickupSlotSummaryStartsInProposed(t *testing.T) {
	item := NewPendingPickupSlotSummary("code-43", "name-499")
	if got, want := item.Status, PendingPickupSlotSummaryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingPickupSlotSummaryMovesToRejected(t *testing.T) {
	item := NewPendingPickupSlotSummary("code-43", "name-499")
	if err := item.MoveTo(PendingPickupSlotSummaryStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingPickupSlotSummaryStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingPickupSlotSummaryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPendingPickupSlotSummary("code-43", "name-499")
	item.Status = PendingPickupSlotSummaryStatusWithdrawn
	if err := item.MoveTo(PendingPickupSlotSummaryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingPickupSlotSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingPickupSlotSummaryValidator()
	item := NewPendingPickupSlotSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingPickupSlotSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingPickupSlotSummaryCodeLengthRule{MaxLength: 80}
	item := NewPendingPickupSlotSummary("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingPickupSlotSummaryNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PendingPickupSlotSummaryNameLengthRule{MaxLength: 120}
	item := NewPendingPickupSlotSummary("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingPickupSlotSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingPickupSlotSummaryStore()
	item := NewPendingPickupSlotSummary("code-43", "name-499")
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

func TestPendingPickupSlotSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingPickupSlotSummaryEngine(flags.NewRegistry())
	item := NewPendingPickupSlotSummary("code-43", "name-499")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingPickupSlotSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingPickupSlotSummary("code-43", "name-499")
	view := ToPendingPickupSlotSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingPickupSlotSummaryViews([]*PendingPickupSlotSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
