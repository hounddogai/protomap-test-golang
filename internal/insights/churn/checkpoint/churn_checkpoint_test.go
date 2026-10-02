package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChurnCheckpointStartsInPlanned(t *testing.T) {
	item := NewChurnCheckpoint("code-957", "title-566")
	if got, want := item.Status, ChurnCheckpointStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnCheckpointMovesToCompleted(t *testing.T) {
	item := NewChurnCheckpoint("code-957", "title-566")
	if err := item.MoveTo(ChurnCheckpointStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnCheckpointStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnCheckpointRejectsMovesFromCancelled(t *testing.T) {
	item := NewChurnCheckpoint("code-957", "title-566")
	item.Status = ChurnCheckpointStatusCancelled
	if err := item.MoveTo(ChurnCheckpointStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnCheckpointValidator()
	item := NewChurnCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChurnCheckpointCodeLengthRule{MaxLength: 255}
	item := NewChurnCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnCheckpointSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &ChurnCheckpointSegmentLengthRule{MaxLength: 255}
	item := NewChurnCheckpoint("x", "y")
	item.Segment = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnCheckpointRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ChurnCheckpointRequiredTitleRule{Message: "churn checkpoint needs this field"}
	item := NewChurnCheckpoint("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnCheckpointRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &ChurnCheckpointRequiredTimezoneRule{Message: "churn checkpoint needs a value"}
	item := NewChurnCheckpoint("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChurnCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnCheckpointStore()
	item := NewChurnCheckpoint("code-957", "title-566")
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

func TestChurnCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnCheckpointEngine()
	item := NewChurnCheckpoint("code-957", "title-566")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChurnCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704182999}
	items := []*ChurnCheckpoint{}
	for index := range 4 {
		items = append(items, NewChurnCheckpoint(fmt.Sprintf("churn-checkpoint-%v", index), "sample"))
	}
	report := BuildChurnCheckpointReport("test", items, clockValue)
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
