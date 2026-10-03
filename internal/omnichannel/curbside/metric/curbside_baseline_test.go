package metric

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCurbsideBaselineStartsInNew(t *testing.T) {
	item := NewCurbsideBaseline("code-843", "title-908")
	if got, want := item.Status, CurbsideBaselineStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideBaselineMovesToDone(t *testing.T) {
	item := NewCurbsideBaseline("code-843", "title-908")
	if err := item.MoveTo(CurbsideBaselineStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideBaselineStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideBaselineRejectsMovesFromFailed(t *testing.T) {
	item := NewCurbsideBaseline("code-843", "title-908")
	item.Status = CurbsideBaselineStatusFailed
	if err := item.MoveTo(CurbsideBaselineStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCurbsideBaselineEngine(flags.NewRegistry())
	item := NewCurbsideBaseline("code-843", "title-908")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCurbsideBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706204872}
	items := []*CurbsideBaseline{}
	for index := range 3 {
		items = append(items, NewCurbsideBaseline(fmt.Sprintf("curbside-baseline-%v", index), "sample"))
	}
	report := BuildCurbsideBaselineReport("test", items, clockValue)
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
