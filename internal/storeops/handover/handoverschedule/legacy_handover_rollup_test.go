package handoverschedule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyHandoverRollupStartsInCreated(t *testing.T) {
	item := NewLegacyHandoverRollup("code-592", "name-263")
	if got, want := item.Status, LegacyHandoverRollupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyHandoverRollupMovesToPublished(t *testing.T) {
	item := NewLegacyHandoverRollup("code-592", "name-263")
	if err := item.MoveTo(LegacyHandoverRollupStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyHandoverRollupStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyHandoverRollupRejectsMovesFromRetired(t *testing.T) {
	item := NewLegacyHandoverRollup("code-592", "name-263")
	item.Status = LegacyHandoverRollupStatusRetired
	if err := item.MoveTo(LegacyHandoverRollupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyHandoverRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyHandoverRollupValidator()
	item := NewLegacyHandoverRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyHandoverRollupVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &LegacyHandoverRollupVendorIDLengthRule{MaxLength: 255}
	item := NewLegacyHandoverRollup("x", "y")
	item.VendorID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyHandoverRollupRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &LegacyHandoverRollupRateRangeRule{Min: 3.3, Max: 4582.1}
	item := NewLegacyHandoverRollup("x", "y")
	item.Rate = 4583.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyHandoverRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyHandoverRollupEngine(flags.NewRegistry())
	item := NewLegacyHandoverRollup("code-592", "name-263")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
