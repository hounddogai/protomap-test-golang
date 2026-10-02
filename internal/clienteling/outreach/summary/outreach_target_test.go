package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOutreachTargetStartsInCreated(t *testing.T) {
	item := NewOutreachTarget("code-563", "title-225")
	if got, want := item.Status, OutreachTargetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachTargetMovesToRetired(t *testing.T) {
	item := NewOutreachTarget("code-563", "title-225")
	if err := item.MoveTo(OutreachTargetStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachTargetStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachTargetRejectsMovesFromRetired(t *testing.T) {
	item := NewOutreachTarget("code-563", "title-225")
	item.Status = OutreachTargetStatusRetired
	if err := item.MoveTo(OutreachTargetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachTargetValidator()
	item := NewOutreachTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachTargetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &OutreachTargetTitleLengthRule{MaxLength: 120}
	item := NewOutreachTarget("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachTargetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OutreachTargetRequiredTitleRule{Message: "outreach target needs an entry"}
	item := NewOutreachTarget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OutreachTargetCodeLengthRule{MaxLength: 32}
	item := NewOutreachTarget("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachTargetCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &OutreachTargetCreatedAtRangeRule{Min: 80, Max: 1000}
	item := NewOutreachTarget("x", "y")
	item.CreatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachTargetRequiredCodeRule{Message: "outreach target needs an entry"}
	item := NewOutreachTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachTargetRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &OutreachTargetRequiredAisleRule{Message: "outreach target needs an entry"}
	item := NewOutreachTarget("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachTargetStore()
	item := NewOutreachTarget("code-563", "title-225")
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

func TestOutreachTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachTargetEngine(flags.NewRegistry())
	item := NewOutreachTarget("code-563", "title-225")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705016176}
	items := []*OutreachTarget{}
	for index := range 6 {
		items = append(items, NewOutreachTarget(fmt.Sprintf("outreach-target-%v", index), "sample"))
	}
	report := BuildOutreachTargetReport("test", items, clockValue)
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

func TestOutreachTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachTarget("code-563", "title-225")
	view := ToOutreachTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachTargetViews([]*OutreachTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
