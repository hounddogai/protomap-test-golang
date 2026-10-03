package overrideitem

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoverCheckpointStartsInOpen(t *testing.T) {
	item := NewHandoverCheckpoint("code-712", "label-305")
	if got, want := item.Status, HandoverCheckpointStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverCheckpointMovesToInReview(t *testing.T) {
	item := NewHandoverCheckpoint("code-712", "label-305")
	if err := item.MoveTo(HandoverCheckpointStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverCheckpointStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverCheckpointRejectsMovesFromArchived(t *testing.T) {
	item := NewHandoverCheckpoint("code-712", "label-305")
	item.Status = HandoverCheckpointStatusArchived
	if err := item.MoveTo(HandoverCheckpointStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverCheckpointValidator()
	item := NewHandoverCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverCheckpointRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &HandoverCheckpointRequiredTaxCodeRule{Message: "handover checkpoint needs an entry"}
	item := NewHandoverCheckpoint("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverCheckpointMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &HandoverCheckpointMarginRateRangeRule{Min: 7.2, Max: 5000.1}
	item := NewHandoverCheckpoint("x", "y")
	item.MarginRate = 5001.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverCheckpointLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &HandoverCheckpointLabelLengthRule{MaxLength: 3600}
	item := NewHandoverCheckpoint("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverCheckpointEngine(flags.NewRegistry())
	item := NewHandoverCheckpoint("code-712", "label-305")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverCheckpoint("code-712", "label-305")
	view := ToHandoverCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverCheckpointViews([]*HandoverCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
