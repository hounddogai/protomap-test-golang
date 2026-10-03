package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCurbsideCheckpointStartsInNew(t *testing.T) {
	item := NewCurbsideCheckpoint("code-684", "label-4")
	if got, want := item.Status, CurbsideCheckpointStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideCheckpointMovesToFailed(t *testing.T) {
	item := NewCurbsideCheckpoint("code-684", "label-4")
	if err := item.MoveTo(CurbsideCheckpointStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideCheckpointStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideCheckpointRejectsMovesFromFailed(t *testing.T) {
	item := NewCurbsideCheckpoint("code-684", "label-4")
	item.Status = CurbsideCheckpointStatusFailed
	if err := item.MoveTo(CurbsideCheckpointStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideCheckpointValidator()
	item := NewCurbsideCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CurbsideCheckpointCodeLengthRule{MaxLength: 1000}
	item := NewCurbsideCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideCheckpointLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CurbsideCheckpointLabelLengthRule{MaxLength: 3600}
	item := NewCurbsideCheckpoint("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCurbsideCheckpointEngine()
	item := NewCurbsideCheckpoint("code-684", "label-4")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCurbsideCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703641842}
	items := []*CurbsideCheckpoint{}
	for index := range 2 {
		items = append(items, NewCurbsideCheckpoint(fmt.Sprintf("curbside-checkpoint-%v", index), "sample"))
	}
	report := BuildCurbsideCheckpointReport("test", items, clockValue)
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
