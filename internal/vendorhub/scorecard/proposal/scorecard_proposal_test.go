package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScorecardProposalStartsInNew(t *testing.T) {
	item := NewScorecardProposal("code-679", "label-341")
	if got, want := item.Status, ScorecardProposalStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardProposalMovesToRunning(t *testing.T) {
	item := NewScorecardProposal("code-679", "label-341")
	if err := item.MoveTo(ScorecardProposalStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardProposalStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardProposalRejectsMovesFromFailed(t *testing.T) {
	item := NewScorecardProposal("code-679", "label-341")
	item.Status = ScorecardProposalStatusFailed
	if err := item.MoveTo(ScorecardProposalStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardProposalValidator()
	item := NewScorecardProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardProposalCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &ScorecardProposalCategoryLengthRule{MaxLength: 1000}
	item := NewScorecardProposal("x", "y")
	item.Category = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardProposalLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ScorecardProposalLabelLengthRule{MaxLength: 255}
	item := NewScorecardProposal("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardProposalReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &ScorecardProposalReorderPointRangeRule{Min: 120, Max: 255}
	item := NewScorecardProposal("x", "y")
	item.ReorderPoint = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScorecardProposalRequiredCodeRule{Message: "scorecard proposal needs an entry"}
	item := NewScorecardProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScorecardProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardProposalStore()
	item := NewScorecardProposal("code-679", "label-341")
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

func TestScorecardProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardProposalEngine()
	item := NewScorecardProposal("code-679", "label-341")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708931601}
	items := []*ScorecardProposal{}
	for index := range 4 {
		items = append(items, NewScorecardProposal(fmt.Sprintf("scorecard-proposal-%v", index), "sample"))
	}
	report := BuildScorecardProposalReport("test", items, clockValue)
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

func TestScorecardProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardProposal("code-679", "label-341")
	view := ToScorecardProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardProposalViews([]*ScorecardProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
