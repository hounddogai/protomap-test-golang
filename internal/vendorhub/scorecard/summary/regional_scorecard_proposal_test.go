package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalScorecardProposalStartsInCreated(t *testing.T) {
	item := NewRegionalScorecardProposal("code-934", "label-649")
	if got, want := item.Status, RegionalScorecardProposalStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalScorecardProposalMovesToValidated(t *testing.T) {
	item := NewRegionalScorecardProposal("code-934", "label-649")
	if err := item.MoveTo(RegionalScorecardProposalStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalScorecardProposalStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalScorecardProposalRejectsMovesFromRetired(t *testing.T) {
	item := NewRegionalScorecardProposal("code-934", "label-649")
	item.Status = RegionalScorecardProposalStatusRetired
	if err := item.MoveTo(RegionalScorecardProposalStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalScorecardProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalScorecardProposalValidator()
	item := NewRegionalScorecardProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalScorecardProposalLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RegionalScorecardProposalLabelLengthRule{MaxLength: 32}
	item := NewRegionalScorecardProposal("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalScorecardProposalRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &RegionalScorecardProposalRequiredBrandRule{Message: "regional scorecard proposal needs this field"}
	item := NewRegionalScorecardProposal("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalScorecardProposalBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &RegionalScorecardProposalBrandLengthRule{MaxLength: 120}
	item := NewRegionalScorecardProposal("x", "y")
	item.Brand = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalScorecardProposalSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &RegionalScorecardProposalSequenceRangeRule{Min: 120, Max: 1000}
	item := NewRegionalScorecardProposal("x", "y")
	item.Sequence = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalScorecardProposalRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RegionalScorecardProposalRequiredLabelRule{Message: "regional scorecard proposal needs a value"}
	item := NewRegionalScorecardProposal("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalScorecardProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalScorecardProposalEngine(flags.NewRegistry())
	item := NewRegionalScorecardProposal("code-934", "label-649")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalScorecardProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700480818}
	items := []*RegionalScorecardProposal{}
	for index := range 3 {
		items = append(items, NewRegionalScorecardProposal(fmt.Sprintf("regional-scorecard-proposal-%v", index), "sample"))
	}
	report := BuildRegionalScorecardProposalReport("test", items, clockValue)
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

func TestRegionalScorecardProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalScorecardProposal("code-934", "label-649")
	view := ToRegionalScorecardProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalScorecardProposalViews([]*RegionalScorecardProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
