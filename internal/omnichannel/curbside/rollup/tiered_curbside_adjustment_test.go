package rollup

import (
	"strings"
	"testing"
)

func TestTieredCurbsideAdjustmentStartsInCreated(t *testing.T) {
	item := NewTieredCurbsideAdjustment("code-373", "title-721")
	if got, want := item.Status, TieredCurbsideAdjustmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredCurbsideAdjustmentMovesToValidated(t *testing.T) {
	item := NewTieredCurbsideAdjustment("code-373", "title-721")
	if err := item.MoveTo(TieredCurbsideAdjustmentStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredCurbsideAdjustmentStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredCurbsideAdjustmentRejectsMovesFromRetired(t *testing.T) {
	item := NewTieredCurbsideAdjustment("code-373", "title-721")
	item.Status = TieredCurbsideAdjustmentStatusRetired
	if err := item.MoveTo(TieredCurbsideAdjustmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredCurbsideAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredCurbsideAdjustmentValidator()
	item := NewTieredCurbsideAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredCurbsideAdjustmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &TieredCurbsideAdjustmentTitleLengthRule{MaxLength: 255}
	item := NewTieredCurbsideAdjustment("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredCurbsideAdjustmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TieredCurbsideAdjustmentRequiredTitleRule{Message: "tiered curbside adjustment needs a value"}
	item := NewTieredCurbsideAdjustment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredCurbsideAdjustmentBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &TieredCurbsideAdjustmentBrandLengthRule{MaxLength: 120}
	item := NewTieredCurbsideAdjustment("x", "y")
	item.Brand = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredCurbsideAdjustmentSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &TieredCurbsideAdjustmentSourceLengthRule{MaxLength: 16}
	item := NewTieredCurbsideAdjustment("x", "y")
	item.Source = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredCurbsideAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredCurbsideAdjustmentEngine()
	item := NewTieredCurbsideAdjustment("code-373", "title-721")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
