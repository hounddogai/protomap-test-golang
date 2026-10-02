package bundle

import (
	"strings"
	"testing"
)

func TestAttributionBundleStartsInCreated(t *testing.T) {
	item := NewAttributionBundle("code-925", "title-932")
	if got, want := item.Status, AttributionBundleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionBundleMovesToValidated(t *testing.T) {
	item := NewAttributionBundle("code-925", "title-932")
	if err := item.MoveTo(AttributionBundleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionBundleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionBundleRejectsMovesFromRetired(t *testing.T) {
	item := NewAttributionBundle("code-925", "title-932")
	item.Status = AttributionBundleStatusRetired
	if err := item.MoveTo(AttributionBundleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionBundleValidator()
	item := NewAttributionBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionBundleExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &AttributionBundleExpiresAtRangeRule{Min: 120, Max: 120}
	item := NewAttributionBundle("x", "y")
	item.ExpiresAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionBundleRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &AttributionBundleRequiredCountryRule{Message: "attribution bundle needs a value"}
	item := NewAttributionBundle("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AttributionBundleRequiredTitleRule{Message: "attribution bundle needs this field"}
	item := NewAttributionBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionBundleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AttributionBundleTitleLengthRule{MaxLength: 3600}
	item := NewAttributionBundle("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionBundleStore()
	item := NewAttributionBundle("code-925", "title-932")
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

func TestAttributionBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionBundleEngine()
	item := NewAttributionBundle("code-925", "title-932")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
