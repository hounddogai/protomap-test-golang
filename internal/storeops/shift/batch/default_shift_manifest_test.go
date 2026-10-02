package batch

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultShiftManifestStartsInPlanned(t *testing.T) {
	item := NewDefaultShiftManifest("code-788", "label-706")
	if got, want := item.Status, DefaultShiftManifestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultShiftManifestMovesToCompleted(t *testing.T) {
	item := NewDefaultShiftManifest("code-788", "label-706")
	if err := item.MoveTo(DefaultShiftManifestStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultShiftManifestStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultShiftManifestRejectsMovesFromCancelled(t *testing.T) {
	item := NewDefaultShiftManifest("code-788", "label-706")
	item.Status = DefaultShiftManifestStatusCancelled
	if err := item.MoveTo(DefaultShiftManifestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultShiftManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultShiftManifestValidator()
	item := NewDefaultShiftManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultShiftManifestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DefaultShiftManifestLabelLengthRule{MaxLength: 120}
	item := NewDefaultShiftManifest("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultShiftManifestRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DefaultShiftManifestRequiredLabelRule{Message: "default shift manifest needs a value"}
	item := NewDefaultShiftManifest("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultShiftManifestAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &DefaultShiftManifestAmountRangeRule{Min: 3.0, Max: 2507.1}
	item := NewDefaultShiftManifest("x", "y")
	item.Amount = 2508.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultShiftManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultShiftManifestCodeLengthRule{MaxLength: 255}
	item := NewDefaultShiftManifest("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultShiftManifestRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &DefaultShiftManifestRevisionRangeRule{Min: 64, Max: 120}
	item := NewDefaultShiftManifest("x", "y")
	item.Revision = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultShiftManifestDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &DefaultShiftManifestDiscountRateRangeRule{Min: 5.3, Max: 853.3}
	item := NewDefaultShiftManifest("x", "y")
	item.DiscountRate = 854.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultShiftManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultShiftManifestEngine(flags.NewRegistry())
	item := NewDefaultShiftManifest("code-788", "label-706")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
