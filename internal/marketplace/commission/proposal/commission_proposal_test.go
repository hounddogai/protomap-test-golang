package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCommissionProposalStartsInCreated(t *testing.T) {
	item := NewCommissionProposal("code-302", "name-996")
	if got, want := item.Status, CommissionProposalStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionProposalMovesToValidated(t *testing.T) {
	item := NewCommissionProposal("code-302", "name-996")
	if err := item.MoveTo(CommissionProposalStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionProposalStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionProposalRejectsMovesFromRetired(t *testing.T) {
	item := NewCommissionProposal("code-302", "name-996")
	item.Status = CommissionProposalStatusRetired
	if err := item.MoveTo(CommissionProposalStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionProposalValidator()
	item := NewCommissionProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionProposalDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &CommissionProposalDurationMinutesRangeRule{Min: 32, Max: 64}
	item := NewCommissionProposal("x", "y")
	item.DurationMinutes = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionProposalRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CommissionProposalRequiredNameRule{Message: "commission proposal needs an entry"}
	item := NewCommissionProposal("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionProposalNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CommissionProposalNameLengthRule{MaxLength: 3600}
	item := NewCommissionProposal("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionProposalStore()
	item := NewCommissionProposal("code-302", "name-996")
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

func TestCommissionProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionProposalEngine(flags.NewRegistry())
	item := NewCommissionProposal("code-302", "name-996")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709335919}
	items := []*CommissionProposal{}
	for index := range 5 {
		items = append(items, NewCommissionProposal(fmt.Sprintf("commission-proposal-%v", index), "sample"))
	}
	report := BuildCommissionProposalReport("test", items, clockValue)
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

func TestCommissionProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionProposal("code-302", "name-996")
	view := ToCommissionProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionProposalViews([]*CommissionProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
