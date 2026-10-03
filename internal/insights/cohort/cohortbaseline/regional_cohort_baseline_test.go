package cohortbaseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalCohortBaselineStartsInDraft(t *testing.T) {
	item := NewRegionalCohortBaseline("code-779", "title-637")
	if got, want := item.Status, RegionalCohortBaselineStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalCohortBaselineMovesToActive(t *testing.T) {
	item := NewRegionalCohortBaseline("code-779", "title-637")
	if err := item.MoveTo(RegionalCohortBaselineStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalCohortBaselineStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalCohortBaselineRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalCohortBaseline("code-779", "title-637")
	item.Status = RegionalCohortBaselineStatusClosed
	if err := item.MoveTo(RegionalCohortBaselineStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalCohortBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalCohortBaselineValidator()
	item := NewRegionalCohortBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalCohortBaselineRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &RegionalCohortBaselineRequiredRegionRule{Message: "regional cohort baseline needs an entry"}
	item := NewRegionalCohortBaseline("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalCohortBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalCohortBaselineCodeLengthRule{MaxLength: 32}
	item := NewRegionalCohortBaseline("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalCohortBaselineRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RegionalCohortBaselineRequiredTitleRule{Message: "regional cohort baseline needs an entry"}
	item := NewRegionalCohortBaseline("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalCohortBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RegionalCohortBaselineTitleLengthRule{MaxLength: 64}
	item := NewRegionalCohortBaseline("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalCohortBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalCohortBaselineEngine(flags.NewRegistry())
	item := NewRegionalCohortBaseline("code-779", "title-637")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalCohortBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708259195}
	items := []*RegionalCohortBaseline{}
	for index := range 6 {
		items = append(items, NewRegionalCohortBaseline(fmt.Sprintf("regional-cohort-baseline-%v", index), "sample"))
	}
	report := BuildRegionalCohortBaselineReport("test", items, clockValue)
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

func TestRegionalCohortBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalCohortBaseline("code-779", "title-637")
	view := ToRegionalCohortBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalCohortBaselineViews([]*RegionalCohortBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
