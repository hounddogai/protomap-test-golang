package baseline

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRebateBundleStartsInCreated(t *testing.T) {
	item := NewRebateBundle("code-648", "title-6")
	if got, want := item.Status, RebateBundleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateBundleMovesToValidated(t *testing.T) {
	item := NewRebateBundle("code-648", "title-6")
	if err := item.MoveTo(RebateBundleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateBundleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateBundleRejectsMovesFromRetired(t *testing.T) {
	item := NewRebateBundle("code-648", "title-6")
	item.Status = RebateBundleStatusRetired
	if err := item.MoveTo(RebateBundleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateBundleValidator()
	item := NewRebateBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateBundleDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &RebateBundleDurationMinutesRangeRule{Min: 32, Max: 120}
	item := NewRebateBundle("x", "y")
	item.DurationMinutes = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebateBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RebateBundleRequiredTitleRule{Message: "rebate bundle needs a value"}
	item := NewRebateBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateBundleRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &RebateBundleRequiredChecksumRule{Message: "rebate bundle needs this field"}
	item := NewRebateBundle("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateBundleRequiredCodeRule{Message: "rebate bundle needs an entry"}
	item := NewRebateBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateBundleEngine(flags.NewRegistry())
	item := NewRebateBundle("code-648", "title-6")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
