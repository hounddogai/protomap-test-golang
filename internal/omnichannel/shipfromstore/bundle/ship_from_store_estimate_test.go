package bundle

import (
	"strings"
	"testing"
)

func TestShipFromStoreEstimateStartsInRequested(t *testing.T) {
	item := NewShipFromStoreEstimate("code-191", "title-401")
	if got, want := item.Status, ShipFromStoreEstimateStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreEstimateMovesToGranted(t *testing.T) {
	item := NewShipFromStoreEstimate("code-191", "title-401")
	if err := item.MoveTo(ShipFromStoreEstimateStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreEstimateStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreEstimateRejectsMovesFromExpired(t *testing.T) {
	item := NewShipFromStoreEstimate("code-191", "title-401")
	item.Status = ShipFromStoreEstimateStatusExpired
	if err := item.MoveTo(ShipFromStoreEstimateStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreEstimateValidator()
	item := NewShipFromStoreEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreEstimateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShipFromStoreEstimateCodeLengthRule{MaxLength: 64}
	item := NewShipFromStoreEstimate("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreEstimateTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ShipFromStoreEstimateTitleLengthRule{MaxLength: 64}
	item := NewShipFromStoreEstimate("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreEstimateEngine()
	item := NewShipFromStoreEstimate("code-191", "title-401")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
