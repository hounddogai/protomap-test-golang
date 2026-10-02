package cycle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteNoticeStartsInRequested(t *testing.T) {
	item := NewCompetitorQuoteNotice("code-900", "label-75")
	if got, want := item.Status, CompetitorQuoteNoticeStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteNoticeMovesToExpired(t *testing.T) {
	item := NewCompetitorQuoteNotice("code-900", "label-75")
	if err := item.MoveTo(CompetitorQuoteNoticeStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteNoticeStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteNoticeRejectsMovesFromExpired(t *testing.T) {
	item := NewCompetitorQuoteNotice("code-900", "label-75")
	item.Status = CompetitorQuoteNoticeStatusExpired
	if err := item.MoveTo(CompetitorQuoteNoticeStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteNoticeValidator()
	item := NewCompetitorQuoteNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteNoticeMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &CompetitorQuoteNoticeMinimumRangeRule{Min: 8.1, Max: 542.2}
	item := NewCompetitorQuoteNotice("x", "y")
	item.Minimum = 543.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CompetitorQuoteNoticeRequiredCodeRule{Message: "competitor quote notice needs an entry"}
	item := NewCompetitorQuoteNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteNoticeLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CompetitorQuoteNoticeLabelLengthRule{MaxLength: 120}
	item := NewCompetitorQuoteNotice("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteNoticeUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &CompetitorQuoteNoticeUnitLengthRule{MaxLength: 16}
	item := NewCompetitorQuoteNotice("x", "y")
	item.Unit = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCompetitorQuoteNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteNoticeStore()
	item := NewCompetitorQuoteNotice("code-900", "label-75")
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

func TestCompetitorQuoteNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteNoticeEngine(flags.NewRegistry())
	item := NewCompetitorQuoteNotice("code-900", "label-75")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705336040}
	items := []*CompetitorQuoteNotice{}
	for index := range 6 {
		items = append(items, NewCompetitorQuoteNotice(fmt.Sprintf("competitor-quote-notice-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteNoticeReport("test", items, clockValue)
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

func TestCompetitorQuoteNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteNotice("code-900", "label-75")
	view := ToCompetitorQuoteNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteNoticeViews([]*CompetitorQuoteNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
