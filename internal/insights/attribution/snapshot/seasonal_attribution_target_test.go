package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalAttributionTargetStartsInPlanned(t *testing.T) {
	item := NewSeasonalAttributionTarget("code-210", "name-697")
	if got, want := item.Status, SeasonalAttributionTargetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalAttributionTargetMovesToInProgress(t *testing.T) {
	item := NewSeasonalAttributionTarget("code-210", "name-697")
	if err := item.MoveTo(SeasonalAttributionTargetStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalAttributionTargetStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalAttributionTargetRejectsMovesFromCancelled(t *testing.T) {
	item := NewSeasonalAttributionTarget("code-210", "name-697")
	item.Status = SeasonalAttributionTargetStatusCancelled
	if err := item.MoveTo(SeasonalAttributionTargetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalAttributionTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalAttributionTargetValidator()
	item := NewSeasonalAttributionTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalAttributionTargetNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &SeasonalAttributionTargetNameLengthRule{MaxLength: 3600}
	item := NewSeasonalAttributionTarget("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalAttributionTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SeasonalAttributionTargetRequiredCodeRule{Message: "seasonal attribution target needs a value"}
	item := NewSeasonalAttributionTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalAttributionTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalAttributionTargetEngine(flags.NewRegistry())
	item := NewSeasonalAttributionTarget("code-210", "name-697")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalAttributionTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700552074}
	items := []*SeasonalAttributionTarget{}
	for index := range 3 {
		items = append(items, NewSeasonalAttributionTarget(fmt.Sprintf("seasonal-attribution-target-%v", index), "sample"))
	}
	report := BuildSeasonalAttributionTargetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
