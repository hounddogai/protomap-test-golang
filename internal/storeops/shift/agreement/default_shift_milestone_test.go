package agreement

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultShiftMilestoneStartsInIdle(t *testing.T) {
	item := NewDefaultShiftMilestone("code-364", "title-340")
	if got, want := item.Status, DefaultShiftMilestoneStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultShiftMilestoneMovesToReady(t *testing.T) {
	item := NewDefaultShiftMilestone("code-364", "title-340")
	if err := item.MoveTo(DefaultShiftMilestoneStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultShiftMilestoneStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultShiftMilestoneRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultShiftMilestone("code-364", "title-340")
	item.Status = DefaultShiftMilestoneStatusStopped
	if err := item.MoveTo(DefaultShiftMilestoneStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDefaultShiftMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultShiftMilestoneStore()
	item := NewDefaultShiftMilestone("code-364", "title-340")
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

func TestDefaultShiftMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701923414}
	items := []*DefaultShiftMilestone{}
	for index := range 4 {
		items = append(items, NewDefaultShiftMilestone(fmt.Sprintf("default-shift-milestone-%v", index), "sample"))
	}
	report := BuildDefaultShiftMilestoneReport("test", items, clockValue)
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
