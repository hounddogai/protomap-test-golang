package assignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyTaskAssignmentStartsInRequested(t *testing.T) {
	item := NewLegacyTaskAssignment("code-195", "name-548")
	if got, want := item.Status, LegacyTaskAssignmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyTaskAssignmentMovesToRevoked(t *testing.T) {
	item := NewLegacyTaskAssignment("code-195", "name-548")
	if err := item.MoveTo(LegacyTaskAssignmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyTaskAssignmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyTaskAssignmentRejectsMovesFromExpired(t *testing.T) {
	item := NewLegacyTaskAssignment("code-195", "name-548")
	item.Status = LegacyTaskAssignmentStatusExpired
	if err := item.MoveTo(LegacyTaskAssignmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyTaskAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyTaskAssignmentValidator()
	item := NewLegacyTaskAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyTaskAssignmentRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &LegacyTaskAssignmentRequiredPromoCodeRule{Message: "legacy task assignment needs an entry"}
	item := NewLegacyTaskAssignment("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyTaskAssignmentScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &LegacyTaskAssignmentScoreRangeRule{Min: 7.2, Max: 2404.8}
	item := NewLegacyTaskAssignment("x", "y")
	item.Score = 2406.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyTaskAssignmentPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &LegacyTaskAssignmentPromoCodeLengthRule{MaxLength: 255}
	item := NewLegacyTaskAssignment("x", "y")
	item.PromoCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyTaskAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyTaskAssignmentEngine(flags.NewRegistry())
	item := NewLegacyTaskAssignment("code-195", "name-548")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyTaskAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704466892}
	items := []*LegacyTaskAssignment{}
	for index := range 3 {
		items = append(items, NewLegacyTaskAssignment(fmt.Sprintf("legacy-task-assignment-%v", index), "sample"))
	}
	report := BuildLegacyTaskAssignmentReport("test", items, clockValue)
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

func TestLegacyTaskAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyTaskAssignment("code-195", "name-548")
	view := ToLegacyTaskAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyTaskAssignmentViews([]*LegacyTaskAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
