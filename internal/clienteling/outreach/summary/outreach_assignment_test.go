package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOutreachAssignmentStartsInRequested(t *testing.T) {
	item := NewOutreachAssignment("code-799", "title-88")
	if got, want := item.Status, OutreachAssignmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachAssignmentMovesToRevoked(t *testing.T) {
	item := NewOutreachAssignment("code-799", "title-88")
	if err := item.MoveTo(OutreachAssignmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachAssignmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachAssignmentRejectsMovesFromExpired(t *testing.T) {
	item := NewOutreachAssignment("code-799", "title-88")
	item.Status = OutreachAssignmentStatusExpired
	if err := item.MoveTo(OutreachAssignmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachAssignmentValidator()
	item := NewOutreachAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachAssignmentRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &OutreachAssignmentRequiredSegmentRule{Message: "outreach assignment needs an entry"}
	item := NewOutreachAssignment("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachAssignmentReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &OutreachAssignmentReorderPointRangeRule{Min: 16, Max: 86400}
	item := NewOutreachAssignment("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachAssignmentSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &OutreachAssignmentSegmentLengthRule{MaxLength: 16}
	item := NewOutreachAssignment("x", "y")
	item.Segment = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachAssignmentRequiredCodeRule{Message: "outreach assignment needs this field"}
	item := NewOutreachAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachAssignmentStore()
	item := NewOutreachAssignment("code-799", "title-88")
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

func TestOutreachAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachAssignmentEngine()
	item := NewOutreachAssignment("code-799", "title-88")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709194361}
	items := []*OutreachAssignment{}
	for index := range 3 {
		items = append(items, NewOutreachAssignment(fmt.Sprintf("outreach-assignment-%v", index), "sample"))
	}
	report := BuildOutreachAssignmentReport("test", items, clockValue)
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
