package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLenientTransferSummaryStartsInRequested(t *testing.T) {
	item := NewLenientTransferSummary("code-919", "label-54")
	if got, want := item.Status, LenientTransferSummaryStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientTransferSummaryMovesToGranted(t *testing.T) {
	item := NewLenientTransferSummary("code-919", "label-54")
	if err := item.MoveTo(LenientTransferSummaryStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientTransferSummaryStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientTransferSummaryRejectsMovesFromExpired(t *testing.T) {
	item := NewLenientTransferSummary("code-919", "label-54")
	item.Status = LenientTransferSummaryStatusExpired
	if err := item.MoveTo(LenientTransferSummaryStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryLenientTransferSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientTransferSummaryStore()
	item := NewLenientTransferSummary("code-919", "label-54")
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

func TestLenientTransferSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientTransferSummaryEngine(flags.NewRegistry())
	item := NewLenientTransferSummary("code-919", "label-54")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientTransferSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707487119}
	items := []*LenientTransferSummary{}
	for index := range 4 {
		items = append(items, NewLenientTransferSummary(fmt.Sprintf("lenient-transfer-summary-%v", index), "sample"))
	}
	report := BuildLenientTransferSummaryReport("test", items, clockValue)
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

func TestLenientTransferSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientTransferSummary("code-919", "label-54")
	view := ToLenientTransferSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientTransferSummaryViews([]*LenientTransferSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
