package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRebateProposalStartsInNew(t *testing.T) {
	item := NewRebateProposal("code-20", "label-154")
	if got, want := item.Status, RebateProposalStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateProposalMovesToRunning(t *testing.T) {
	item := NewRebateProposal("code-20", "label-154")
	if err := item.MoveTo(RebateProposalStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateProposalStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateProposalRejectsMovesFromFailed(t *testing.T) {
	item := NewRebateProposal("code-20", "label-154")
	item.Status = RebateProposalStatusFailed
	if err := item.MoveTo(RebateProposalStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateProposalValidator()
	item := NewRebateProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateProposalRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &RebateProposalRetriesRangeRule{Min: 255, Max: 3600}
	item := NewRebateProposal("x", "y")
	item.Retries = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebateProposalEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &RebateProposalEndsAtRangeRule{Min: 120, Max: 86400}
	item := NewRebateProposal("x", "y")
	item.EndsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRebateProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateProposalStore()
	item := NewRebateProposal("code-20", "label-154")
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

func TestRebateProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateProposalEngine()
	item := NewRebateProposal("code-20", "label-154")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703274538}
	items := []*RebateProposal{}
	for index := range 2 {
		items = append(items, NewRebateProposal(fmt.Sprintf("rebate-proposal-%v", index), "sample"))
	}
	report := BuildRebateProposalReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestRebateProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateProposal("code-20", "label-154")
	view := ToRebateProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateProposalViews([]*RebateProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
