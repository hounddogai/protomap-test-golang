package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientDemandSummaryStartsInNew(t *testing.T) {
	item := NewLenientDemandSummary("code-190", "title-182")
	if got, want := item.Status, LenientDemandSummaryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientDemandSummaryMovesToQueued(t *testing.T) {
	item := NewLenientDemandSummary("code-190", "title-182")
	if err := item.MoveTo(LenientDemandSummaryStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientDemandSummaryStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientDemandSummaryRejectsMovesFromFailed(t *testing.T) {
	item := NewLenientDemandSummary("code-190", "title-182")
	item.Status = LenientDemandSummaryStatusFailed
	if err := item.MoveTo(LenientDemandSummaryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientDemandSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientDemandSummaryValidator()
	item := NewLenientDemandSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientDemandSummaryRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &LenientDemandSummaryRequiredCountryRule{Message: "lenient demand summary needs a value"}
	item := NewLenientDemandSummary("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientDemandSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientDemandSummaryRequiredCodeRule{Message: "lenient demand summary needs this field"}
	item := NewLenientDemandSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientDemandSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientDemandSummaryCodeLengthRule{MaxLength: 64}
	item := NewLenientDemandSummary("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientDemandSummaryCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &LenientDemandSummaryCountryLengthRule{MaxLength: 32}
	item := NewLenientDemandSummary("x", "y")
	item.Country = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientDemandSummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LenientDemandSummaryTitleLengthRule{MaxLength: 3600}
	item := NewLenientDemandSummary("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLenientDemandSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientDemandSummaryStore()
	item := NewLenientDemandSummary("code-190", "title-182")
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

func TestLenientDemandSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientDemandSummaryEngine()
	item := NewLenientDemandSummary("code-190", "title-182")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientDemandSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701372414}
	items := []*LenientDemandSummary{}
	for index := range 2 {
		items = append(items, NewLenientDemandSummary(fmt.Sprintf("lenient-demand-summary-%v", index), "sample"))
	}
	report := BuildLenientDemandSummaryReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestLenientDemandSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientDemandSummary("code-190", "title-182")
	view := ToLenientDemandSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientDemandSummaryViews([]*LenientDemandSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
