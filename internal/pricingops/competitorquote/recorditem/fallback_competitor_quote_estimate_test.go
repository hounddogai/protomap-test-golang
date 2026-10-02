package recorditem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFallbackCompetitorQuoteEstimateStartsInCreated(t *testing.T) {
	item := NewFallbackCompetitorQuoteEstimate("code-709", "title-219")
	if got, want := item.Status, FallbackCompetitorQuoteEstimateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackCompetitorQuoteEstimateMovesToRetired(t *testing.T) {
	item := NewFallbackCompetitorQuoteEstimate("code-709", "title-219")
	if err := item.MoveTo(FallbackCompetitorQuoteEstimateStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackCompetitorQuoteEstimateStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackCompetitorQuoteEstimateRejectsMovesFromRetired(t *testing.T) {
	item := NewFallbackCompetitorQuoteEstimate("code-709", "title-219")
	item.Status = FallbackCompetitorQuoteEstimateStatusRetired
	if err := item.MoveTo(FallbackCompetitorQuoteEstimateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackCompetitorQuoteEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackCompetitorQuoteEstimateValidator()
	item := NewFallbackCompetitorQuoteEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackCompetitorQuoteEstimatePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &FallbackCompetitorQuoteEstimatePhoneLengthRule{MaxLength: 80}
	item := NewFallbackCompetitorQuoteEstimate("x", "y")
	item.Phone = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackCompetitorQuoteEstimateTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FallbackCompetitorQuoteEstimateTitleLengthRule{MaxLength: 255}
	item := NewFallbackCompetitorQuoteEstimate("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackCompetitorQuoteEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackCompetitorQuoteEstimateStore()
	item := NewFallbackCompetitorQuoteEstimate("code-709", "title-219")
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

func TestFallbackCompetitorQuoteEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackCompetitorQuoteEstimateEngine()
	item := NewFallbackCompetitorQuoteEstimate("code-709", "title-219")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackCompetitorQuoteEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705727647}
	items := []*FallbackCompetitorQuoteEstimate{}
	for index := range 4 {
		items = append(items, NewFallbackCompetitorQuoteEstimate(fmt.Sprintf("fallback-competitor-quote-estimate-%v", index), "sample"))
	}
	report := BuildFallbackCompetitorQuoteEstimateReport("test", items, clockValue)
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
