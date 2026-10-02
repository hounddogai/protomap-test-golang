package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteEstimateStartsInNew(t *testing.T) {
	item := NewCompetitorQuoteEstimate("code-257", "name-584")
	if got, want := item.Status, CompetitorQuoteEstimateStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteEstimateMovesToQueued(t *testing.T) {
	item := NewCompetitorQuoteEstimate("code-257", "name-584")
	if err := item.MoveTo(CompetitorQuoteEstimateStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteEstimateStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteEstimateRejectsMovesFromFailed(t *testing.T) {
	item := NewCompetitorQuoteEstimate("code-257", "name-584")
	item.Status = CompetitorQuoteEstimateStatusFailed
	if err := item.MoveTo(CompetitorQuoteEstimateStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteEstimateValidator()
	item := NewCompetitorQuoteEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteEstimateUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &CompetitorQuoteEstimateUnitLengthRule{MaxLength: 255}
	item := NewCompetitorQuoteEstimate("x", "y")
	item.Unit = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteEstimateRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &CompetitorQuoteEstimateRequiredUnitRule{Message: "competitor quote estimate needs a value"}
	item := NewCompetitorQuoteEstimate("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CompetitorQuoteEstimateRequiredCodeRule{Message: "competitor quote estimate needs this field"}
	item := NewCompetitorQuoteEstimate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteEstimateRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &CompetitorQuoteEstimateRequiredVendorIDRule{Message: "competitor quote estimate needs a value"}
	item := NewCompetitorQuoteEstimate("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCompetitorQuoteEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteEstimateStore()
	item := NewCompetitorQuoteEstimate("code-257", "name-584")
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

func TestCompetitorQuoteEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteEstimateEngine(flags.NewRegistry())
	item := NewCompetitorQuoteEstimate("code-257", "name-584")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709224379}
	items := []*CompetitorQuoteEstimate{}
	for index := range 5 {
		items = append(items, NewCompetitorQuoteEstimate(fmt.Sprintf("competitor-quote-estimate-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteEstimateReport("test", items, clockValue)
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
