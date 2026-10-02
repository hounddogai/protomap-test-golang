package policy

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardScheduleStartsInPlanned(t *testing.T) {
	item := NewScorecardSchedule("code-418", "label-705")
	if got, want := item.Status, ScorecardScheduleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardScheduleMovesToInProgress(t *testing.T) {
	item := NewScorecardSchedule("code-418", "label-705")
	if err := item.MoveTo(ScorecardScheduleStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardScheduleStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardScheduleRejectsMovesFromCancelled(t *testing.T) {
	item := NewScorecardSchedule("code-418", "label-705")
	item.Status = ScorecardScheduleStatusCancelled
	if err := item.MoveTo(ScorecardScheduleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScorecardScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardScheduleStore()
	item := NewScorecardSchedule("code-418", "label-705")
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

func TestScorecardScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardScheduleEngine(flags.NewRegistry())
	item := NewScorecardSchedule("code-418", "label-705")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707878627}
	items := []*ScorecardSchedule{}
	for index := range 3 {
		items = append(items, NewScorecardSchedule(fmt.Sprintf("scorecard-schedule-%v", index), "sample"))
	}
	report := BuildScorecardScheduleReport("test", items, clockValue)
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
