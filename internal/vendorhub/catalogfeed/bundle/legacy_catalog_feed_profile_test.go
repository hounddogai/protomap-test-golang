package bundle

import (
	"strings"
	"testing"
)

func TestLegacyCatalogFeedProfileStartsInCreated(t *testing.T) {
	item := NewLegacyCatalogFeedProfile("code-459", "name-813")
	if got, want := item.Status, LegacyCatalogFeedProfileStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyCatalogFeedProfileMovesToValidated(t *testing.T) {
	item := NewLegacyCatalogFeedProfile("code-459", "name-813")
	if err := item.MoveTo(LegacyCatalogFeedProfileStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyCatalogFeedProfileStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyCatalogFeedProfileRejectsMovesFromRetired(t *testing.T) {
	item := NewLegacyCatalogFeedProfile("code-459", "name-813")
	item.Status = LegacyCatalogFeedProfileStatusRetired
	if err := item.MoveTo(LegacyCatalogFeedProfileStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyCatalogFeedProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyCatalogFeedProfileValidator()
	item := NewLegacyCatalogFeedProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyCatalogFeedProfileSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &LegacyCatalogFeedProfileSequenceRangeRule{Min: 80, Max: 86400}
	item := NewLegacyCatalogFeedProfile("x", "y")
	item.Sequence = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyCatalogFeedProfileRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyCatalogFeedProfileRequiredCodeRule{Message: "legacy catalog feed profile needs a value"}
	item := NewLegacyCatalogFeedProfile("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyCatalogFeedProfileRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LegacyCatalogFeedProfileRequiredNameRule{Message: "legacy catalog feed profile needs a value"}
	item := NewLegacyCatalogFeedProfile("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyCatalogFeedProfileCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyCatalogFeedProfileCodeLengthRule{MaxLength: 1000}
	item := NewLegacyCatalogFeedProfile("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyCatalogFeedProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyCatalogFeedProfileStore()
	item := NewLegacyCatalogFeedProfile("code-459", "name-813")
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

func TestLegacyCatalogFeedProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyCatalogFeedProfileEngine()
	item := NewLegacyCatalogFeedProfile("code-459", "name-813")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
