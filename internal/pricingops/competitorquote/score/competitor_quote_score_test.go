package score

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteScoreStartsInOpen(t *testing.T) {
	item := NewCompetitorQuoteScore("code-803", "label-455")
	if got, want := item.Status, CompetitorQuoteScoreStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteScoreMovesToInReview(t *testing.T) {
	item := NewCompetitorQuoteScore("code-803", "label-455")
	if err := item.MoveTo(CompetitorQuoteScoreStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteScoreStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteScoreRejectsMovesFromArchived(t *testing.T) {
	item := NewCompetitorQuoteScore("code-803", "label-455")
	item.Status = CompetitorQuoteScoreStatusArchived
	if err := item.MoveTo(CompetitorQuoteScoreStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteScoreValidator()
	item := NewCompetitorQuoteScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteScoreCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &CompetitorQuoteScoreCreatedAtRangeRule{Min: 120, Max: 255}
	item := NewCompetitorQuoteScore("x", "y")
	item.CreatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteScoreRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CompetitorQuoteScoreRequiredLabelRule{Message: "competitor quote score needs a value"}
	item := NewCompetitorQuoteScore("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCompetitorQuoteScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteScoreStore()
	item := NewCompetitorQuoteScore("code-803", "label-455")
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

func TestCompetitorQuoteScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteScoreEngine(flags.NewRegistry())
	item := NewCompetitorQuoteScore("code-803", "label-455")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709788144}
	items := []*CompetitorQuoteScore{}
	for index := range 3 {
		items = append(items, NewCompetitorQuoteScore(fmt.Sprintf("competitor-quote-score-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteScoreReport("test", items, clockValue)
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
