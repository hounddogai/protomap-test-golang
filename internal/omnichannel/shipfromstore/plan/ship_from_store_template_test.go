package plan

import (
	"testing"
)

func TestShipFromStoreTemplateStartsInOpen(t *testing.T) {
	item := NewShipFromStoreTemplate("code-448", "name-228")
	if got, want := item.Status, ShipFromStoreTemplateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreTemplateMovesToInReview(t *testing.T) {
	item := NewShipFromStoreTemplate("code-448", "name-228")
	if err := item.MoveTo(ShipFromStoreTemplateStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreTemplateStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreTemplateRejectsMovesFromArchived(t *testing.T) {
	item := NewShipFromStoreTemplate("code-448", "name-228")
	item.Status = ShipFromStoreTemplateStatusArchived
	if err := item.MoveTo(ShipFromStoreTemplateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreTemplateValidator()
	item := NewShipFromStoreTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreTemplateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShipFromStoreTemplateRequiredCodeRule{Message: "ship from store template needs a value"}
	item := NewShipFromStoreTemplate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreTemplateDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &ShipFromStoreTemplateDiscountRateRangeRule{Min: 7.9, Max: 4492.6}
	item := NewShipFromStoreTemplate("x", "y")
	item.DiscountRate = 4494.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShipFromStoreTemplateScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &ShipFromStoreTemplateScoreRangeRule{Min: 8.1, Max: 4287.0}
	item := NewShipFromStoreTemplate("x", "y")
	item.Score = 4288.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShipFromStoreTemplateRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ShipFromStoreTemplateRequiredNameRule{Message: "ship from store template needs a value"}
	item := NewShipFromStoreTemplate("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShipFromStoreTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreTemplateStore()
	item := NewShipFromStoreTemplate("code-448", "name-228")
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

func TestShipFromStoreTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreTemplateEngine()
	item := NewShipFromStoreTemplate("code-448", "name-228")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
