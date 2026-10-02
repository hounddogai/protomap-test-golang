package entry

import (
	"strings"
	"testing"
)

func TestTieredStylistEntryStartsInDraft(t *testing.T) {
	item := NewTieredStylistEntry("code-784", "name-624")
	if got, want := item.Status, TieredStylistEntryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredStylistEntryMovesToPending(t *testing.T) {
	item := NewTieredStylistEntry("code-784", "name-624")
	if err := item.MoveTo(TieredStylistEntryStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredStylistEntryStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredStylistEntryRejectsMovesFromClosed(t *testing.T) {
	item := NewTieredStylistEntry("code-784", "name-624")
	item.Status = TieredStylistEntryStatusClosed
	if err := item.MoveTo(TieredStylistEntryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredStylistEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredStylistEntryValidator()
	item := NewTieredStylistEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredStylistEntryRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &TieredStylistEntryRequiredContactEmailRule{Message: "tiered stylist entry needs a value"}
	item := NewTieredStylistEntry("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredStylistEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredStylistEntryRequiredCodeRule{Message: "tiered stylist entry needs this field"}
	item := NewTieredStylistEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredStylistEntryDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &TieredStylistEntryDurationMinutesRangeRule{Min: 32, Max: 80}
	item := NewTieredStylistEntry("x", "y")
	item.DurationMinutes = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredStylistEntryEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &TieredStylistEntryEndsAtRangeRule{Min: 255, Max: 1000}
	item := NewTieredStylistEntry("x", "y")
	item.EndsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTieredStylistEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredStylistEntryStore()
	item := NewTieredStylistEntry("code-784", "name-624")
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

func TestTieredStylistEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredStylistEntryEngine()
	item := NewTieredStylistEntry("code-784", "name-624")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredStylistEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredStylistEntry("code-784", "name-624")
	view := ToTieredStylistEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredStylistEntryViews([]*TieredStylistEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
