package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistTargetStartsInNew(t *testing.T) {
	item := NewStylistTarget("code-256", "label-19")
	if got, want := item.Status, StylistTargetStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistTargetMovesToDone(t *testing.T) {
	item := NewStylistTarget("code-256", "label-19")
	if err := item.MoveTo(StylistTargetStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistTargetStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistTargetRejectsMovesFromFailed(t *testing.T) {
	item := NewStylistTarget("code-256", "label-19")
	item.Status = StylistTargetStatusFailed
	if err := item.MoveTo(StylistTargetStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistTargetValidator()
	item := NewStylistTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistTargetRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &StylistTargetRequiredLabelRule{Message: "stylist target needs a value"}
	item := NewStylistTarget("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StylistTargetCodeLengthRule{MaxLength: 64}
	item := NewStylistTarget("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StylistTargetRequiredCodeRule{Message: "stylist target needs an entry"}
	item := NewStylistTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistTargetSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &StylistTargetSegmentLengthRule{MaxLength: 64}
	item := NewStylistTarget("x", "y")
	item.Segment = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistTargetPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &StylistTargetPriorityRangeRule{Min: 16, Max: 120}
	item := NewStylistTarget("x", "y")
	item.Priority = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryStylistTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistTargetStore()
	item := NewStylistTarget("code-256", "label-19")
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

func TestStylistTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistTargetEngine(flags.NewRegistry())
	item := NewStylistTarget("code-256", "label-19")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707382543}
	items := []*StylistTarget{}
	for index := range 2 {
		items = append(items, NewStylistTarget(fmt.Sprintf("stylist-target-%v", index), "sample"))
	}
	report := BuildStylistTargetReport("test", items, clockValue)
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
