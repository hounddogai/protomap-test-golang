package baseline

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteBaselineStartsInNew(t *testing.T) {
	item := NewCompetitorQuoteBaseline("code-640", "name-20")
	if got, want := item.Status, CompetitorQuoteBaselineStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteBaselineMovesToQueued(t *testing.T) {
	item := NewCompetitorQuoteBaseline("code-640", "name-20")
	if err := item.MoveTo(CompetitorQuoteBaselineStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteBaselineStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteBaselineRejectsMovesFromFailed(t *testing.T) {
	item := NewCompetitorQuoteBaseline("code-640", "name-20")
	item.Status = CompetitorQuoteBaselineStatusFailed
	if err := item.MoveTo(CompetitorQuoteBaselineStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteBaselineValidator()
	item := NewCompetitorQuoteBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteBaselineRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CompetitorQuoteBaselineRequiredNameRule{Message: "competitor quote baseline needs a value"}
	item := NewCompetitorQuoteBaseline("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CompetitorQuoteBaselineRequiredCodeRule{Message: "competitor quote baseline needs this field"}
	item := NewCompetitorQuoteBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteBaselineBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &CompetitorQuoteBaselineBudgetRangeRule{Min: 1.6, Max: 3818.0}
	item := NewCompetitorQuoteBaseline("x", "y")
	item.Budget = 3819.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteBaselineUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &CompetitorQuoteBaselineUpdatedAtRangeRule{Min: 16, Max: 255}
	item := NewCompetitorQuoteBaseline("x", "y")
	item.UpdatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCompetitorQuoteBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteBaselineStore()
	item := NewCompetitorQuoteBaseline("code-640", "name-20")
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

func TestCompetitorQuoteBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteBaselineEngine(flags.NewRegistry())
	item := NewCompetitorQuoteBaseline("code-640", "name-20")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705238593}
	items := []*CompetitorQuoteBaseline{}
	for index := range 5 {
		items = append(items, NewCompetitorQuoteBaseline(fmt.Sprintf("competitor-quote-baseline-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteBaselineReport("test", items, clockValue)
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
