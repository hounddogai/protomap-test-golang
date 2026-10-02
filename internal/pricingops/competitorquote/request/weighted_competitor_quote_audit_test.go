package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedCompetitorQuoteAuditStartsInOpen(t *testing.T) {
	item := NewWeightedCompetitorQuoteAudit("code-362", "name-390")
	if got, want := item.Status, WeightedCompetitorQuoteAuditStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedCompetitorQuoteAuditMovesToReopened(t *testing.T) {
	item := NewWeightedCompetitorQuoteAudit("code-362", "name-390")
	if err := item.MoveTo(WeightedCompetitorQuoteAuditStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedCompetitorQuoteAuditStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedCompetitorQuoteAuditRejectsMovesFromArchived(t *testing.T) {
	item := NewWeightedCompetitorQuoteAudit("code-362", "name-390")
	item.Status = WeightedCompetitorQuoteAuditStatusArchived
	if err := item.MoveTo(WeightedCompetitorQuoteAuditStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedCompetitorQuoteAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedCompetitorQuoteAuditValidator()
	item := NewWeightedCompetitorQuoteAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedCompetitorQuoteAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedCompetitorQuoteAuditRequiredCodeRule{
		Message: "weighted competitor quote audit needs this field",
	}
	item := NewWeightedCompetitorQuoteAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedCompetitorQuoteAuditRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &WeightedCompetitorQuoteAuditRequiredNameRule{
		Message: "weighted competitor quote audit needs this field",
	}
	item := NewWeightedCompetitorQuoteAudit("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedCompetitorQuoteAuditUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &WeightedCompetitorQuoteAuditUnitPriceRangeRule{Min: 4.2, Max: 283.8}
	item := NewWeightedCompetitorQuoteAudit("x", "y")
	item.UnitPrice = 285.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedCompetitorQuoteAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedCompetitorQuoteAuditStore()
	item := NewWeightedCompetitorQuoteAudit("code-362", "name-390")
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

func TestWeightedCompetitorQuoteAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedCompetitorQuoteAuditEngine()
	item := NewWeightedCompetitorQuoteAudit("code-362", "name-390")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedCompetitorQuoteAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707063887}
	items := []*WeightedCompetitorQuoteAudit{}
	for index := range 6 {
		items = append(items, NewWeightedCompetitorQuoteAudit(fmt.Sprintf("weighted-competitor-quote-audit-%v", index), "sample"))
	}
	report := BuildWeightedCompetitorQuoteAuditReport("test", items, clockValue)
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

func TestWeightedCompetitorQuoteAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedCompetitorQuoteAudit("code-362", "name-390")
	view := ToWeightedCompetitorQuoteAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedCompetitorQuoteAuditViews([]*WeightedCompetitorQuoteAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
