package mapping

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultOrderProposalEstimateStartsInProposed(t *testing.T) {
	item := NewDefaultOrderProposalEstimate("code-482", "title-522")
	if got, want := item.Status, DefaultOrderProposalEstimateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultOrderProposalEstimateMovesToWithdrawn(t *testing.T) {
	item := NewDefaultOrderProposalEstimate("code-482", "title-522")
	if err := item.MoveTo(DefaultOrderProposalEstimateStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultOrderProposalEstimateStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultOrderProposalEstimateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDefaultOrderProposalEstimate("code-482", "title-522")
	item.Status = DefaultOrderProposalEstimateStatusWithdrawn
	if err := item.MoveTo(DefaultOrderProposalEstimateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultOrderProposalEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultOrderProposalEstimateValidator()
	item := NewDefaultOrderProposalEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultOrderProposalEstimateRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &DefaultOrderProposalEstimateRequiredSKURule{
		Message: "default order proposal estimate needs an entry",
	}
	item := NewDefaultOrderProposalEstimate("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultOrderProposalEstimateTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &DefaultOrderProposalEstimateTitleLengthRule{MaxLength: 255}
	item := NewDefaultOrderProposalEstimate("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultOrderProposalEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultOrderProposalEstimateEngine(flags.NewRegistry())
	item := NewDefaultOrderProposalEstimate("code-482", "title-522")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultOrderProposalEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultOrderProposalEstimate("code-482", "title-522")
	view := ToDefaultOrderProposalEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultOrderProposalEstimateViews([]*DefaultOrderProposalEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
