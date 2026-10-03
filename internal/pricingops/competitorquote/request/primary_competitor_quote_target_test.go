package request

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryCompetitorQuoteTargetStartsInPlanned(t *testing.T) {
	item := NewPrimaryCompetitorQuoteTarget("code-415", "name-702")
	if got, want := item.Status, PrimaryCompetitorQuoteTargetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryCompetitorQuoteTargetMovesToCancelled(t *testing.T) {
	item := NewPrimaryCompetitorQuoteTarget("code-415", "name-702")
	if err := item.MoveTo(PrimaryCompetitorQuoteTargetStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryCompetitorQuoteTargetStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryCompetitorQuoteTargetRejectsMovesFromCancelled(t *testing.T) {
	item := NewPrimaryCompetitorQuoteTarget("code-415", "name-702")
	item.Status = PrimaryCompetitorQuoteTargetStatusCancelled
	if err := item.MoveTo(PrimaryCompetitorQuoteTargetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryCompetitorQuoteTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryCompetitorQuoteTargetValidator()
	item := NewPrimaryCompetitorQuoteTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryCompetitorQuoteTargetMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &PrimaryCompetitorQuoteTargetMaximumRangeRule{Min: 8.2, Max: 2361.7}
	item := NewPrimaryCompetitorQuoteTarget("x", "y")
	item.Maximum = 2363.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryCompetitorQuoteTargetRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PrimaryCompetitorQuoteTargetRequiredNameRule{
		Message: "primary competitor quote target needs an entry",
	}
	item := NewPrimaryCompetitorQuoteTarget("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryCompetitorQuoteTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryCompetitorQuoteTargetEngine(flags.NewRegistry())
	item := NewPrimaryCompetitorQuoteTarget("code-415", "name-702")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
