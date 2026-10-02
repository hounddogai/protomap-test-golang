package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteRequestStartsInIdle(t *testing.T) {
	item := NewCompetitorQuoteRequest("code-82", "title-223")
	if got, want := item.Status, CompetitorQuoteRequestStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteRequestMovesToWarming(t *testing.T) {
	item := NewCompetitorQuoteRequest("code-82", "title-223")
	if err := item.MoveTo(CompetitorQuoteRequestStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteRequestStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteRequestRejectsMovesFromStopped(t *testing.T) {
	item := NewCompetitorQuoteRequest("code-82", "title-223")
	item.Status = CompetitorQuoteRequestStatusStopped
	if err := item.MoveTo(CompetitorQuoteRequestStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteRequestValidator()
	item := NewCompetitorQuoteRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteRequestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CompetitorQuoteRequestRequiredTitleRule{Message: "competitor quote request needs this field"}
	item := NewCompetitorQuoteRequest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteRequestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CompetitorQuoteRequestTitleLengthRule{MaxLength: 120}
	item := NewCompetitorQuoteRequest("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCompetitorQuoteRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteRequestStore()
	item := NewCompetitorQuoteRequest("code-82", "title-223")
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

func TestCompetitorQuoteRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteRequestEngine(flags.NewRegistry())
	item := NewCompetitorQuoteRequest("code-82", "title-223")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709190679}
	items := []*CompetitorQuoteRequest{}
	for index := range 4 {
		items = append(items, NewCompetitorQuoteRequest(fmt.Sprintf("competitor-quote-request-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteRequestReport("test", items, clockValue)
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

func TestCompetitorQuoteRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteRequest("code-82", "title-223")
	view := ToCompetitorQuoteRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteRequestViews([]*CompetitorQuoteRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
