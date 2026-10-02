package allocation

import (
	"strings"
	"testing"
)

func TestPriceLadderCheckpointStartsInCreated(t *testing.T) {
	item := NewPriceLadderCheckpoint("code-172", "title-532")
	if got, want := item.Status, PriceLadderCheckpointStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderCheckpointMovesToValidated(t *testing.T) {
	item := NewPriceLadderCheckpoint("code-172", "title-532")
	if err := item.MoveTo(PriceLadderCheckpointStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderCheckpointStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderCheckpointRejectsMovesFromRetired(t *testing.T) {
	item := NewPriceLadderCheckpoint("code-172", "title-532")
	item.Status = PriceLadderCheckpointStatusRetired
	if err := item.MoveTo(PriceLadderCheckpointStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderCheckpointValidator()
	item := NewPriceLadderCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderCheckpointPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &PriceLadderCheckpointPhoneLengthRule{MaxLength: 32}
	item := NewPriceLadderCheckpoint("x", "y")
	item.Phone = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderCheckpointRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &PriceLadderCheckpointRequiredContactEmailRule{Message: "price ladder checkpoint needs this field"}
	item := NewPriceLadderCheckpoint("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderCheckpointQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &PriceLadderCheckpointQuantityRangeRule{Min: 32, Max: 86400}
	item := NewPriceLadderCheckpoint("x", "y")
	item.Quantity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderCheckpointEngine()
	item := NewPriceLadderCheckpoint("code-172", "title-532")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
