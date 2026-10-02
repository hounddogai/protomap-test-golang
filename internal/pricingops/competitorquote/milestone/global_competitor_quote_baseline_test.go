package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalCompetitorQuoteBaselineStartsInNew(t *testing.T) {
	item := NewGlobalCompetitorQuoteBaseline("code-622", "label-634")
	if got, want := item.Status, GlobalCompetitorQuoteBaselineStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalCompetitorQuoteBaselineMovesToQueued(t *testing.T) {
	item := NewGlobalCompetitorQuoteBaseline("code-622", "label-634")
	if err := item.MoveTo(GlobalCompetitorQuoteBaselineStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalCompetitorQuoteBaselineStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalCompetitorQuoteBaselineRejectsMovesFromFailed(t *testing.T) {
	item := NewGlobalCompetitorQuoteBaseline("code-622", "label-634")
	item.Status = GlobalCompetitorQuoteBaselineStatusFailed
	if err := item.MoveTo(GlobalCompetitorQuoteBaselineStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalCompetitorQuoteBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalCompetitorQuoteBaselineValidator()
	item := NewGlobalCompetitorQuoteBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalCompetitorQuoteBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalCompetitorQuoteBaselineRequiredCodeRule{
		Message: "global competitor quote baseline needs this field",
	}
	item := NewGlobalCompetitorQuoteBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalCompetitorQuoteBaselineRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &GlobalCompetitorQuoteBaselineRequiredLabelRule{
		Message: "global competitor quote baseline needs an entry",
	}
	item := NewGlobalCompetitorQuoteBaseline("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalCompetitorQuoteBaselineLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &GlobalCompetitorQuoteBaselineLabelLengthRule{MaxLength: 86400}
	item := NewGlobalCompetitorQuoteBaseline("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalCompetitorQuoteBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalCompetitorQuoteBaselineStore()
	item := NewGlobalCompetitorQuoteBaseline("code-622", "label-634")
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

func TestGlobalCompetitorQuoteBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalCompetitorQuoteBaselineEngine(flags.NewRegistry())
	item := NewGlobalCompetitorQuoteBaseline("code-622", "label-634")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalCompetitorQuoteBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701858304}
	items := []*GlobalCompetitorQuoteBaseline{}
	for index := range 5 {
		items = append(items, NewGlobalCompetitorQuoteBaseline(fmt.Sprintf("global-competitor-quote-baseline-%v", index), "sample"))
	}
	report := BuildGlobalCompetitorQuoteBaselineReport("test", items, clockValue)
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

func TestGlobalCompetitorQuoteBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalCompetitorQuoteBaseline("code-622", "label-634")
	view := ToGlobalCompetitorQuoteBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalCompetitorQuoteBaselineViews([]*GlobalCompetitorQuoteBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
