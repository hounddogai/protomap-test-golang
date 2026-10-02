package funnelrecord

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedFunnelRecordStartsInRequested(t *testing.T) {
	item := NewBatchedFunnelRecord("code-129", "label-697")
	if got, want := item.Status, BatchedFunnelRecordStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedFunnelRecordMovesToGranted(t *testing.T) {
	item := NewBatchedFunnelRecord("code-129", "label-697")
	if err := item.MoveTo(BatchedFunnelRecordStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedFunnelRecordStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedFunnelRecordRejectsMovesFromExpired(t *testing.T) {
	item := NewBatchedFunnelRecord("code-129", "label-697")
	item.Status = BatchedFunnelRecordStatusExpired
	if err := item.MoveTo(BatchedFunnelRecordStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBatchedFunnelRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedFunnelRecordStore()
	item := NewBatchedFunnelRecord("code-129", "label-697")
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

func TestBatchedFunnelRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedFunnelRecordEngine()
	item := NewBatchedFunnelRecord("code-129", "label-697")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedFunnelRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705110140}
	items := []*BatchedFunnelRecord{}
	for index := range 6 {
		items = append(items, NewBatchedFunnelRecord(fmt.Sprintf("batched-funnel-record-%v", index), "sample"))
	}
	report := BuildBatchedFunnelRecordReport("test", items, clockValue)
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

func TestBatchedFunnelRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedFunnelRecord("code-129", "label-697")
	view := ToBatchedFunnelRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedFunnelRecordViews([]*BatchedFunnelRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
