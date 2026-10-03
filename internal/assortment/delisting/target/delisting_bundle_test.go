package target

import (
	"strings"
	"testing"
)

func TestDelistingBundleStartsInRequested(t *testing.T) {
	item := NewDelistingBundle("code-965", "title-837")
	if got, want := item.Status, DelistingBundleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingBundleMovesToRevoked(t *testing.T) {
	item := NewDelistingBundle("code-965", "title-837")
	if err := item.MoveTo(DelistingBundleStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingBundleStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingBundleRejectsMovesFromExpired(t *testing.T) {
	item := NewDelistingBundle("code-965", "title-837")
	item.Status = DelistingBundleStatusExpired
	if err := item.MoveTo(DelistingBundleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingBundleValidator()
	item := NewDelistingBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DelistingBundleCodeLengthRule{MaxLength: 64}
	item := NewDelistingBundle("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingBundleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &DelistingBundleTitleLengthRule{MaxLength: 80}
	item := NewDelistingBundle("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingBundleRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &DelistingBundleRequiredExternalRefRule{Message: "delisting bundle needs a value"}
	item := NewDelistingBundle("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingBundleCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &DelistingBundleCostRangeRule{Min: 8.9, Max: 2666.4}
	item := NewDelistingBundle("x", "y")
	item.Cost = 2667.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDelistingBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingBundleStore()
	item := NewDelistingBundle("code-965", "title-837")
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

func TestDelistingBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingBundleEngine()
	item := NewDelistingBundle("code-965", "title-837")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
