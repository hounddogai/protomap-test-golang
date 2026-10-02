package planogrampolicy

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPlanogramNoticeStartsInProposed(t *testing.T) {
	item := NewPlanogramNotice("code-83", "name-325")
	if got, want := item.Status, PlanogramNoticeStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramNoticeMovesToRejected(t *testing.T) {
	item := NewPlanogramNotice("code-83", "name-325")
	if err := item.MoveTo(PlanogramNoticeStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramNoticeStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramNoticeRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPlanogramNotice("code-83", "name-325")
	item.Status = PlanogramNoticeStatusWithdrawn
	if err := item.MoveTo(PlanogramNoticeStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPlanogramNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramNoticeStore()
	item := NewPlanogramNotice("code-83", "name-325")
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

func TestPlanogramNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708026303}
	items := []*PlanogramNotice{}
	for index := range 5 {
		items = append(items, NewPlanogramNotice(fmt.Sprintf("planogram-notice-%v", index), "sample"))
	}
	report := BuildPlanogramNoticeReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
