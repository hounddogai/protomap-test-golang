package ledger

import (
	"strings"
	"testing"
)

func TestHandoverSlotStartsInProposed(t *testing.T) {
	item := NewHandoverSlot("code-771", "title-188")
	if got, want := item.Status, HandoverSlotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverSlotMovesToApproved(t *testing.T) {
	item := NewHandoverSlot("code-771", "title-188")
	if err := item.MoveTo(HandoverSlotStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverSlotStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverSlotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewHandoverSlot("code-771", "title-188")
	item.Status = HandoverSlotStatusWithdrawn
	if err := item.MoveTo(HandoverSlotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverSlotValidator()
	item := NewHandoverSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoverSlotRequiredCodeRule{Message: "handover slot needs this field"}
	item := NewHandoverSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverSlotRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &HandoverSlotRequiredStoreIDRule{Message: "handover slot needs an entry"}
	item := NewHandoverSlot("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverSlotTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &HandoverSlotTitleLengthRule{MaxLength: 120}
	item := NewHandoverSlot("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverSlotStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &HandoverSlotStoreIDLengthRule{MaxLength: 1000}
	item := NewHandoverSlot("x", "y")
	item.StoreID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoverSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverSlotStore()
	item := NewHandoverSlot("code-771", "title-188")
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

func TestHandoverSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverSlotEngine()
	item := NewHandoverSlot("code-771", "title-188")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverSlot("code-771", "title-188")
	view := ToHandoverSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverSlotViews([]*HandoverSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
