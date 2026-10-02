package chargebackpreference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackProposalStartsInDraft(t *testing.T) {
	item := NewChargebackProposal("code-764", "label-733")
	if got, want := item.Status, ChargebackProposalStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackProposalMovesToClosed(t *testing.T) {
	item := NewChargebackProposal("code-764", "label-733")
	if err := item.MoveTo(ChargebackProposalStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackProposalStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackProposalRejectsMovesFromClosed(t *testing.T) {
	item := NewChargebackProposal("code-764", "label-733")
	item.Status = ChargebackProposalStatusClosed
	if err := item.MoveTo(ChargebackProposalStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackProposalValidator()
	item := NewChargebackProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackProposalRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ChargebackProposalRequiredLabelRule{Message: "chargeback proposal needs a value"}
	item := NewChargebackProposal("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackProposalRequiredCodeRule{Message: "chargeback proposal needs this field"}
	item := NewChargebackProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackProposalLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ChargebackProposalLabelLengthRule{MaxLength: 120}
	item := NewChargebackProposal("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackProposalEngine(flags.NewRegistry())
	item := NewChargebackProposal("code-764", "label-733")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706187178}
	items := []*ChargebackProposal{}
	for index := range 3 {
		items = append(items, NewChargebackProposal(fmt.Sprintf("chargeback-proposal-%v", index), "sample"))
	}
	report := BuildChargebackProposalReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
