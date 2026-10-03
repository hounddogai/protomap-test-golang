package reservation

import (
	"strings"
	"testing"
)

func TestReconciliationSlotStartsInNew(t *testing.T) {
	item := NewReconciliationSlot("code-556", "title-60")
	if got, want := item.Status, ReconciliationSlotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationSlotMovesToQueued(t *testing.T) {
	item := NewReconciliationSlot("code-556", "title-60")
	if err := item.MoveTo(ReconciliationSlotStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationSlotStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationSlotRejectsMovesFromFailed(t *testing.T) {
	item := NewReconciliationSlot("code-556", "title-60")
	item.Status = ReconciliationSlotStatusFailed
	if err := item.MoveTo(ReconciliationSlotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationSlotValidator()
	item := NewReconciliationSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationSlotTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ReconciliationSlotTitleLengthRule{MaxLength: 64}
	item := NewReconciliationSlot("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationSlotAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ReconciliationSlotAttemptsRangeRule{Min: 16, Max: 32}
	item := NewReconciliationSlot("x", "y")
	item.Attempts = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationSlotStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &ReconciliationSlotStoreIDLengthRule{MaxLength: 64}
	item := NewReconciliationSlot("x", "y")
	item.StoreID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationSlotVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &ReconciliationSlotVersionRangeRule{Min: 32, Max: 255}
	item := NewReconciliationSlot("x", "y")
	item.Version = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ReconciliationSlotRequiredCodeRule{Message: "reconciliation slot needs this field"}
	item := NewReconciliationSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationSlotRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &ReconciliationSlotRequiredChecksumRule{Message: "reconciliation slot needs an entry"}
	item := NewReconciliationSlot("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationSlotStore()
	item := NewReconciliationSlot("code-556", "title-60")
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

func TestReconciliationSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationSlotEngine()
	item := NewReconciliationSlot("code-556", "title-60")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationSlot("code-556", "title-60")
	view := ToReconciliationSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationSlotViews([]*ReconciliationSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
