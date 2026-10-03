package exception

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOutreachMilestoneStartsInNew(t *testing.T) {
	item := NewOutreachMilestone("code-246", "label-850")
	if got, want := item.Status, OutreachMilestoneStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachMilestoneMovesToRunning(t *testing.T) {
	item := NewOutreachMilestone("code-246", "label-850")
	if err := item.MoveTo(OutreachMilestoneStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachMilestoneStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachMilestoneRejectsMovesFromFailed(t *testing.T) {
	item := NewOutreachMilestone("code-246", "label-850")
	item.Status = OutreachMilestoneStatusFailed
	if err := item.MoveTo(OutreachMilestoneStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryOutreachMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachMilestoneStore()
	item := NewOutreachMilestone("code-246", "label-850")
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

func TestOutreachMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701072757}
	items := []*OutreachMilestone{}
	for index := range 2 {
		items = append(items, NewOutreachMilestone(fmt.Sprintf("outreach-milestone-%v", index), "sample"))
	}
	report := BuildOutreachMilestoneReport("test", items, clockValue)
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
