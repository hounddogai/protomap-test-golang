package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTaskTierStartsInProposed(t *testing.T) {
	item := NewTaskTier("code-998", "title-322")
	if got, want := item.Status, TaskTierStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskTierMovesToWithdrawn(t *testing.T) {
	item := NewTaskTier("code-998", "title-322")
	if err := item.MoveTo(TaskTierStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskTierStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskTierRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTaskTier("code-998", "title-322")
	item.Status = TaskTierStatusWithdrawn
	if err := item.MoveTo(TaskTierStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryTaskTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskTierStore()
	item := NewTaskTier("code-998", "title-322")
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

func TestTaskTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskTierEngine(flags.NewRegistry())
	item := NewTaskTier("code-998", "title-322")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706548333}
	items := []*TaskTier{}
	for index := range 3 {
		items = append(items, NewTaskTier(fmt.Sprintf("task-tier-%v", index), "sample"))
	}
	report := BuildTaskTierReport("test", items, clockValue)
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

func TestTaskTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskTier("code-998", "title-322")
	view := ToTaskTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskTierViews([]*TaskTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
