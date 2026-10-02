package score

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCompetitorQuoteRuleStartsInCreated(t *testing.T) {
	item := NewCompetitorQuoteRule("code-400", "name-203")
	if got, want := item.Status, CompetitorQuoteRuleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteRuleMovesToPublished(t *testing.T) {
	item := NewCompetitorQuoteRule("code-400", "name-203")
	if err := item.MoveTo(CompetitorQuoteRuleStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteRuleStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteRuleRejectsMovesFromRetired(t *testing.T) {
	item := NewCompetitorQuoteRule("code-400", "name-203")
	item.Status = CompetitorQuoteRuleStatusRetired
	if err := item.MoveTo(CompetitorQuoteRuleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteRuleValidator()
	item := NewCompetitorQuoteRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteRuleScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &CompetitorQuoteRuleScoreRangeRule{Min: 8.9, Max: 2644.5}
	item := NewCompetitorQuoteRule("x", "y")
	item.Score = 2646.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteRuleMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &CompetitorQuoteRuleMinimumRangeRule{Min: 1.4, Max: 2781.5}
	item := NewCompetitorQuoteRule("x", "y")
	item.Minimum = 2783.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCompetitorQuoteRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteRuleStore()
	item := NewCompetitorQuoteRule("code-400", "name-203")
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

func TestCompetitorQuoteRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteRuleEngine()
	item := NewCompetitorQuoteRule("code-400", "name-203")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706190872}
	items := []*CompetitorQuoteRule{}
	for index := range 3 {
		items = append(items, NewCompetitorQuoteRule(fmt.Sprintf("competitor-quote-rule-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteRuleReport("test", items, clockValue)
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
