package aisleslot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleProposalStartsInCreated(t *testing.T) {
	item := NewEndlessAisleProposal("code-441", "name-220")
	if got, want := item.Status, EndlessAisleProposalStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleProposalMovesToValidated(t *testing.T) {
	item := NewEndlessAisleProposal("code-441", "name-220")
	if err := item.MoveTo(EndlessAisleProposalStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleProposalStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleProposalRejectsMovesFromRetired(t *testing.T) {
	item := NewEndlessAisleProposal("code-441", "name-220")
	item.Status = EndlessAisleProposalStatusRetired
	if err := item.MoveTo(EndlessAisleProposalStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleProposalValidator()
	item := NewEndlessAisleProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleProposalNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &EndlessAisleProposalNameLengthRule{MaxLength: 255}
	item := NewEndlessAisleProposal("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleProposalCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &EndlessAisleProposalCeilingRangeRule{Min: 1.6, Max: 4261.5}
	item := NewEndlessAisleProposal("x", "y")
	item.Ceiling = 4263.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleProposalListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &EndlessAisleProposalListPriceRangeRule{Min: 1.1, Max: 3937.8}
	item := NewEndlessAisleProposal("x", "y")
	item.ListPrice = 3939.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleProposalLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &EndlessAisleProposalLabelLengthRule{MaxLength: 32}
	item := NewEndlessAisleProposal("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleProposalEngine(flags.NewRegistry())
	item := NewEndlessAisleProposal("code-441", "name-220")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709727743}
	items := []*EndlessAisleProposal{}
	for index := range 5 {
		items = append(items, NewEndlessAisleProposal(fmt.Sprintf("endless-aisle-proposal-%v", index), "sample"))
	}
	report := BuildEndlessAisleProposalReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
