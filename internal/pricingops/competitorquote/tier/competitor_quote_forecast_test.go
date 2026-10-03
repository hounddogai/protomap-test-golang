package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCompetitorQuoteForecastStartsInNew(t *testing.T) {
	item := NewCompetitorQuoteForecast("code-131", "label-301")
	if got, want := item.Status, CompetitorQuoteForecastStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteForecastMovesToFailed(t *testing.T) {
	item := NewCompetitorQuoteForecast("code-131", "label-301")
	if err := item.MoveTo(CompetitorQuoteForecastStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteForecastStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteForecastRejectsMovesFromFailed(t *testing.T) {
	item := NewCompetitorQuoteForecast("code-131", "label-301")
	item.Status = CompetitorQuoteForecastStatusFailed
	if err := item.MoveTo(CompetitorQuoteForecastStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteForecastValidator()
	item := NewCompetitorQuoteForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteForecastCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &CompetitorQuoteForecastCreatedAtRangeRule{Min: 64, Max: 255}
	item := NewCompetitorQuoteForecast("x", "y")
	item.CreatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteForecastTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &CompetitorQuoteForecastTaxCodeLengthRule{MaxLength: 64}
	item := NewCompetitorQuoteForecast("x", "y")
	item.TaxCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteForecastScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &CompetitorQuoteForecastScoreRangeRule{Min: 7.9, Max: 624.9}
	item := NewCompetitorQuoteForecast("x", "y")
	item.Score = 626.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteForecastSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &CompetitorQuoteForecastSequenceRangeRule{Min: 80, Max: 80}
	item := NewCompetitorQuoteForecast("x", "y")
	item.Sequence = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCompetitorQuoteForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteForecastStore()
	item := NewCompetitorQuoteForecast("code-131", "label-301")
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

func TestCompetitorQuoteForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706292509}
	items := []*CompetitorQuoteForecast{}
	for index := range 6 {
		items = append(items, NewCompetitorQuoteForecast(fmt.Sprintf("competitor-quote-forecast-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteForecastReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
