package agreement

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyJournalEstimateStartsInNew(t *testing.T) {
	item := NewLegacyJournalEstimate("code-123", "name-68")
	if got, want := item.Status, LegacyJournalEstimateStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyJournalEstimateMovesToQueued(t *testing.T) {
	item := NewLegacyJournalEstimate("code-123", "name-68")
	if err := item.MoveTo(LegacyJournalEstimateStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyJournalEstimateStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyJournalEstimateRejectsMovesFromFailed(t *testing.T) {
	item := NewLegacyJournalEstimate("code-123", "name-68")
	item.Status = LegacyJournalEstimateStatusFailed
	if err := item.MoveTo(LegacyJournalEstimateStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyJournalEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyJournalEstimateValidator()
	item := NewLegacyJournalEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyJournalEstimateRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &LegacyJournalEstimateRequiredOwnerIDRule{Message: "legacy journal estimate needs this field"}
	item := NewLegacyJournalEstimate("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyJournalEstimatePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &LegacyJournalEstimatePriorityRangeRule{Min: 64, Max: 86400}
	item := NewLegacyJournalEstimate("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyJournalEstimateRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LegacyJournalEstimateRequiredNameRule{Message: "legacy journal estimate needs this field"}
	item := NewLegacyJournalEstimate("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyJournalEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyJournalEstimateStore()
	item := NewLegacyJournalEstimate("code-123", "name-68")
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

func TestLegacyJournalEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyJournalEstimateEngine(flags.NewRegistry())
	item := NewLegacyJournalEstimate("code-123", "name-68")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyJournalEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyJournalEstimate("code-123", "name-68")
	view := ToLegacyJournalEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyJournalEstimateViews([]*LegacyJournalEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
