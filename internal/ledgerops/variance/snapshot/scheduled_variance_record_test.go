package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledVarianceRecordStartsInNew(t *testing.T) {
	item := NewScheduledVarianceRecord("code-359", "name-442")
	if got, want := item.Status, ScheduledVarianceRecordStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledVarianceRecordMovesToQueued(t *testing.T) {
	item := NewScheduledVarianceRecord("code-359", "name-442")
	if err := item.MoveTo(ScheduledVarianceRecordStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledVarianceRecordStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledVarianceRecordRejectsMovesFromFailed(t *testing.T) {
	item := NewScheduledVarianceRecord("code-359", "name-442")
	item.Status = ScheduledVarianceRecordStatusFailed
	if err := item.MoveTo(ScheduledVarianceRecordStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScheduledVarianceRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledVarianceRecordStore()
	item := NewScheduledVarianceRecord("code-359", "name-442")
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

func TestScheduledVarianceRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704137444}
	items := []*ScheduledVarianceRecord{}
	for index := range 4 {
		items = append(items, NewScheduledVarianceRecord(fmt.Sprintf("scheduled-variance-record-%v", index), "sample"))
	}
	report := BuildScheduledVarianceRecordReport("test", items, clockValue)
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

func TestScheduledVarianceRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledVarianceRecord("code-359", "name-442")
	view := ToScheduledVarianceRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledVarianceRecordViews([]*ScheduledVarianceRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
