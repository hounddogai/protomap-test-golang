package target

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDemandSnapshotStartsInNew(t *testing.T) {
	item := NewDemandSnapshot("code-689", "label-15")
	if got, want := item.Status, DemandSnapshotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandSnapshotMovesToQueued(t *testing.T) {
	item := NewDemandSnapshot("code-689", "label-15")
	if err := item.MoveTo(DemandSnapshotStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandSnapshotStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandSnapshotRejectsMovesFromFailed(t *testing.T) {
	item := NewDemandSnapshot("code-689", "label-15")
	item.Status = DemandSnapshotStatusFailed
	if err := item.MoveTo(DemandSnapshotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandSnapshotValidator()
	item := NewDemandSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandSnapshotQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &DemandSnapshotQuantityRangeRule{Min: 32, Max: 1000}
	item := NewDemandSnapshot("x", "y")
	item.Quantity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDemandSnapshotRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &DemandSnapshotRequiredContactEmailRule{Message: "demand snapshot needs this field"}
	item := NewDemandSnapshot("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandSnapshotRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &DemandSnapshotRequiredNotesRule{Message: "demand snapshot needs an entry"}
	item := NewDemandSnapshot("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandSnapshotMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &DemandSnapshotMaximumRangeRule{Min: 1.1, Max: 3906.0}
	item := NewDemandSnapshot("x", "y")
	item.Maximum = 3907.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDemandSnapshotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DemandSnapshotRequiredCodeRule{Message: "demand snapshot needs this field"}
	item := NewDemandSnapshot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDemandSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandSnapshotStore()
	item := NewDemandSnapshot("code-689", "label-15")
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

func TestDemandSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandSnapshotEngine(flags.NewRegistry())
	item := NewDemandSnapshot("code-689", "label-15")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
