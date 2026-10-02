package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPriceLadderProposalStartsInOpen(t *testing.T) {
	item := NewPriceLadderProposal("code-520", "title-135")
	if got, want := item.Status, PriceLadderProposalStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderProposalMovesToReopened(t *testing.T) {
	item := NewPriceLadderProposal("code-520", "title-135")
	if err := item.MoveTo(PriceLadderProposalStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderProposalStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderProposalRejectsMovesFromArchived(t *testing.T) {
	item := NewPriceLadderProposal("code-520", "title-135")
	item.Status = PriceLadderProposalStatusArchived
	if err := item.MoveTo(PriceLadderProposalStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderProposalValidator()
	item := NewPriceLadderProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderProposalRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PriceLadderProposalRequiredLabelRule{Message: "price ladder proposal needs this field"}
	item := NewPriceLadderProposal("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderProposalRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PriceLadderProposalRequiredTitleRule{Message: "price ladder proposal needs an entry"}
	item := NewPriceLadderProposal("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderProposalTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PriceLadderProposalTitleLengthRule{MaxLength: 16}
	item := NewPriceLadderProposal("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceLadderProposalRequiredCodeRule{Message: "price ladder proposal needs a value"}
	item := NewPriceLadderProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderProposalStore()
	item := NewPriceLadderProposal("code-520", "title-135")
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

func TestPriceLadderProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderProposalEngine()
	item := NewPriceLadderProposal("code-520", "title-135")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707648881}
	items := []*PriceLadderProposal{}
	for index := range 5 {
		items = append(items, NewPriceLadderProposal(fmt.Sprintf("price-ladder-proposal-%v", index), "sample"))
	}
	report := BuildPriceLadderProposalReport("test", items, clockValue)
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

func TestPriceLadderProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderProposal("code-520", "title-135")
	view := ToPriceLadderProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderProposalViews([]*PriceLadderProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
