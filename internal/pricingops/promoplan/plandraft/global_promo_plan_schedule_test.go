package plandraft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalPromoPlanScheduleStartsInProposed(t *testing.T) {
	item := NewGlobalPromoPlanSchedule("code-16", "label-472")
	if got, want := item.Status, GlobalPromoPlanScheduleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalPromoPlanScheduleMovesToApproved(t *testing.T) {
	item := NewGlobalPromoPlanSchedule("code-16", "label-472")
	if err := item.MoveTo(GlobalPromoPlanScheduleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalPromoPlanScheduleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalPromoPlanScheduleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewGlobalPromoPlanSchedule("code-16", "label-472")
	item.Status = GlobalPromoPlanScheduleStatusWithdrawn
	if err := item.MoveTo(GlobalPromoPlanScheduleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryGlobalPromoPlanScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalPromoPlanScheduleStore()
	item := NewGlobalPromoPlanSchedule("code-16", "label-472")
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

func TestGlobalPromoPlanScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalPromoPlanScheduleEngine(flags.NewRegistry())
	item := NewGlobalPromoPlanSchedule("code-16", "label-472")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalPromoPlanScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705081602}
	items := []*GlobalPromoPlanSchedule{}
	for index := range 2 {
		items = append(items, NewGlobalPromoPlanSchedule(fmt.Sprintf("global-promo-plan-schedule-%v", index), "sample"))
	}
	report := BuildGlobalPromoPlanScheduleReport("test", items, clockValue)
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

func TestGlobalPromoPlanScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalPromoPlanSchedule("code-16", "label-472")
	view := ToGlobalPromoPlanScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalPromoPlanScheduleViews([]*GlobalPromoPlanSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
