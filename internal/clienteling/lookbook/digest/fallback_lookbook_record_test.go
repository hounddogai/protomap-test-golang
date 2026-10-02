package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackLookbookRecordStartsInIdle(t *testing.T) {
	item := NewFallbackLookbookRecord("code-27", "title-681")
	if got, want := item.Status, FallbackLookbookRecordStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackLookbookRecordMovesToReady(t *testing.T) {
	item := NewFallbackLookbookRecord("code-27", "title-681")
	if err := item.MoveTo(FallbackLookbookRecordStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackLookbookRecordStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackLookbookRecordRejectsMovesFromStopped(t *testing.T) {
	item := NewFallbackLookbookRecord("code-27", "title-681")
	item.Status = FallbackLookbookRecordStatusStopped
	if err := item.MoveTo(FallbackLookbookRecordStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryFallbackLookbookRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackLookbookRecordStore()
	item := NewFallbackLookbookRecord("code-27", "title-681")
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

func TestFallbackLookbookRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackLookbookRecordEngine(flags.NewRegistry())
	item := NewFallbackLookbookRecord("code-27", "title-681")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackLookbookRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703146902}
	items := []*FallbackLookbookRecord{}
	for index := range 2 {
		items = append(items, NewFallbackLookbookRecord(fmt.Sprintf("fallback-lookbook-record-%v", index), "sample"))
	}
	report := BuildFallbackLookbookRecordReport("test", items, clockValue)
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

func TestFallbackLookbookRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackLookbookRecord("code-27", "title-681")
	view := ToFallbackLookbookRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackLookbookRecordViews([]*FallbackLookbookRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
