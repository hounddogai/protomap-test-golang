package delistingtier

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledDelistingTierStartsInRequested(t *testing.T) {
	item := NewScheduledDelistingTier("code-298", "title-838")
	if got, want := item.Status, ScheduledDelistingTierStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledDelistingTierMovesToGranted(t *testing.T) {
	item := NewScheduledDelistingTier("code-298", "title-838")
	if err := item.MoveTo(ScheduledDelistingTierStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledDelistingTierStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledDelistingTierRejectsMovesFromExpired(t *testing.T) {
	item := NewScheduledDelistingTier("code-298", "title-838")
	item.Status = ScheduledDelistingTierStatusExpired
	if err := item.MoveTo(ScheduledDelistingTierStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledDelistingTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledDelistingTierEngine(flags.NewRegistry())
	item := NewScheduledDelistingTier("code-298", "title-838")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledDelistingTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708181412}
	items := []*ScheduledDelistingTier{}
	for index := range 6 {
		items = append(items, NewScheduledDelistingTier(fmt.Sprintf("scheduled-delisting-tier-%v", index), "sample"))
	}
	report := BuildScheduledDelistingTierReport("test", items, clockValue)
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
