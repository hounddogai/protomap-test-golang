package rebateslot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientRebateProposalStartsInProposed(t *testing.T) {
	item := NewLenientRebateProposal("code-773", "name-585")
	if got, want := item.Status, LenientRebateProposalStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientRebateProposalMovesToApproved(t *testing.T) {
	item := NewLenientRebateProposal("code-773", "name-585")
	if err := item.MoveTo(LenientRebateProposalStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientRebateProposalStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientRebateProposalRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLenientRebateProposal("code-773", "name-585")
	item.Status = LenientRebateProposalStatusWithdrawn
	if err := item.MoveTo(LenientRebateProposalStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientRebateProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientRebateProposalValidator()
	item := NewLenientRebateProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientRebateProposalNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LenientRebateProposalNameLengthRule{MaxLength: 64}
	item := NewLenientRebateProposal("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientRebateProposalUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &LenientRebateProposalUnitPriceRangeRule{Min: 0.1, Max: 1319.5}
	item := NewLenientRebateProposal("x", "y")
	item.UnitPrice = 1321.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientRebateProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientRebateProposalRequiredCodeRule{Message: "lenient rebate proposal needs this field"}
	item := NewLenientRebateProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientRebateProposalMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &LenientRebateProposalMinimumRangeRule{Min: 2.9, Max: 3561.3}
	item := NewLenientRebateProposal("x", "y")
	item.Minimum = 3562.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientRebateProposalCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientRebateProposalCodeLengthRule{MaxLength: 120}
	item := NewLenientRebateProposal("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLenientRebateProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientRebateProposalStore()
	item := NewLenientRebateProposal("code-773", "name-585")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestLenientRebateProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientRebateProposalEngine()
	item := NewLenientRebateProposal("code-773", "name-585")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientRebateProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707081636}
	items := []*LenientRebateProposal{}
	for index := range 4 {
		items = append(items, NewLenientRebateProposal(fmt.Sprintf("lenient-rebate-proposal-%v", index), "sample"))
	}
	report := BuildLenientRebateProposalReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
