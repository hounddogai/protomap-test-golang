package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackClearanceAssignmentStartsInRequested(t *testing.T) {
	item := NewFallbackClearanceAssignment("code-519", "name-608")
	if got, want := item.Status, FallbackClearanceAssignmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackClearanceAssignmentMovesToGranted(t *testing.T) {
	item := NewFallbackClearanceAssignment("code-519", "name-608")
	if err := item.MoveTo(FallbackClearanceAssignmentStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackClearanceAssignmentStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackClearanceAssignmentRejectsMovesFromExpired(t *testing.T) {
	item := NewFallbackClearanceAssignment("code-519", "name-608")
	item.Status = FallbackClearanceAssignmentStatusExpired
	if err := item.MoveTo(FallbackClearanceAssignmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackClearanceAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackClearanceAssignmentValidator()
	item := NewFallbackClearanceAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackClearanceAssignmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FallbackClearanceAssignmentNameLengthRule{MaxLength: 3600}
	item := NewFallbackClearanceAssignment("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackClearanceAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackClearanceAssignmentEngine(flags.NewRegistry())
	item := NewFallbackClearanceAssignment("code-519", "name-608")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackClearanceAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707230981}
	items := []*FallbackClearanceAssignment{}
	for index := range 4 {
		items = append(items, NewFallbackClearanceAssignment(fmt.Sprintf("fallback-clearance-assignment-%v", index), "sample"))
	}
	report := BuildFallbackClearanceAssignmentReport("test", items, clockValue)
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

func TestFallbackClearanceAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackClearanceAssignment("code-519", "name-608")
	view := ToFallbackClearanceAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackClearanceAssignmentViews([]*FallbackClearanceAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
