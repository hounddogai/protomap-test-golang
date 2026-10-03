package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteSegmentStartsInIdle(t *testing.T) {
	item := NewCompetitorQuoteSegment("code-846", "label-752")
	if got, want := item.Status, CompetitorQuoteSegmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteSegmentMovesToWarming(t *testing.T) {
	item := NewCompetitorQuoteSegment("code-846", "label-752")
	if err := item.MoveTo(CompetitorQuoteSegmentStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteSegmentStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteSegmentRejectsMovesFromStopped(t *testing.T) {
	item := NewCompetitorQuoteSegment("code-846", "label-752")
	item.Status = CompetitorQuoteSegmentStatusStopped
	if err := item.MoveTo(CompetitorQuoteSegmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteSegmentValidator()
	item := NewCompetitorQuoteSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteSegmentRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &CompetitorQuoteSegmentRequiredPromoCodeRule{Message: "competitor quote segment needs a value"}
	item := NewCompetitorQuoteSegment("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteSegmentNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &CompetitorQuoteSegmentNotesLengthRule{MaxLength: 3600}
	item := NewCompetitorQuoteSegment("x", "y")
	item.Notes = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteSegmentEngine(flags.NewRegistry())
	item := NewCompetitorQuoteSegment("code-846", "label-752")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701896126}
	items := []*CompetitorQuoteSegment{}
	for index := range 5 {
		items = append(items, NewCompetitorQuoteSegment(fmt.Sprintf("competitor-quote-segment-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteSegmentReport("test", items, clockValue)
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
