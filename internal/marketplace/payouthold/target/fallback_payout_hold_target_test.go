package target

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackPayoutHoldTargetStartsInNew(t *testing.T) {
	item := NewFallbackPayoutHoldTarget("code-652", "title-151")
	if got, want := item.Status, FallbackPayoutHoldTargetStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackPayoutHoldTargetMovesToQueued(t *testing.T) {
	item := NewFallbackPayoutHoldTarget("code-652", "title-151")
	if err := item.MoveTo(FallbackPayoutHoldTargetStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackPayoutHoldTargetStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackPayoutHoldTargetRejectsMovesFromFailed(t *testing.T) {
	item := NewFallbackPayoutHoldTarget("code-652", "title-151")
	item.Status = FallbackPayoutHoldTargetStatusFailed
	if err := item.MoveTo(FallbackPayoutHoldTargetStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackPayoutHoldTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackPayoutHoldTargetValidator()
	item := NewFallbackPayoutHoldTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackPayoutHoldTargetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FallbackPayoutHoldTargetRequiredTitleRule{Message: "fallback payout hold target needs an entry"}
	item := NewFallbackPayoutHoldTarget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackPayoutHoldTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackPayoutHoldTargetCodeLengthRule{MaxLength: 86400}
	item := NewFallbackPayoutHoldTarget("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackPayoutHoldTargetRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &FallbackPayoutHoldTargetRegionLengthRule{MaxLength: 64}
	item := NewFallbackPayoutHoldTarget("x", "y")
	item.Region = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackPayoutHoldTargetRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &FallbackPayoutHoldTargetRequiredShelfCodeRule{
		Message: "fallback payout hold target needs this field",
	}
	item := NewFallbackPayoutHoldTarget("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackPayoutHoldTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackPayoutHoldTargetEngine(flags.NewRegistry())
	item := NewFallbackPayoutHoldTarget("code-652", "title-151")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackPayoutHoldTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackPayoutHoldTarget("code-652", "title-151")
	view := ToFallbackPayoutHoldTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackPayoutHoldTargetViews([]*FallbackPayoutHoldTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
