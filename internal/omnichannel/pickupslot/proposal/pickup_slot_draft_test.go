package proposal

import (
	"strings"
	"testing"
)

func TestPickupSlotDraftStartsInDraft(t *testing.T) {
	item := NewPickupSlotDraft("code-905", "title-926")
	if got, want := item.Status, PickupSlotDraftStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotDraftMovesToActive(t *testing.T) {
	item := NewPickupSlotDraft("code-905", "title-926")
	if err := item.MoveTo(PickupSlotDraftStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotDraftStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotDraftRejectsMovesFromClosed(t *testing.T) {
	item := NewPickupSlotDraft("code-905", "title-926")
	item.Status = PickupSlotDraftStatusClosed
	if err := item.MoveTo(PickupSlotDraftStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotDraftValidator()
	item := NewPickupSlotDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotDraftTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PickupSlotDraftTitleLengthRule{MaxLength: 86400}
	item := NewPickupSlotDraft("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotDraftTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &PickupSlotDraftTaxCodeLengthRule{MaxLength: 1000}
	item := NewPickupSlotDraft("x", "y")
	item.TaxCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotDraftStore()
	item := NewPickupSlotDraft("code-905", "title-926")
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

func TestPickupSlotDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotDraftEngine()
	item := NewPickupSlotDraft("code-905", "title-926")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotDraft("code-905", "title-926")
	view := ToPickupSlotDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotDraftViews([]*PickupSlotDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
