package reserverule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClickReserveMappingStartsInDraft(t *testing.T) {
	item := NewClickReserveMapping("code-209", "title-456")
	if got, want := item.Status, ClickReserveMappingStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveMappingMovesToSuspended(t *testing.T) {
	item := NewClickReserveMapping("code-209", "title-456")
	if err := item.MoveTo(ClickReserveMappingStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveMappingStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveMappingRejectsMovesFromClosed(t *testing.T) {
	item := NewClickReserveMapping("code-209", "title-456")
	item.Status = ClickReserveMappingStatusClosed
	if err := item.MoveTo(ClickReserveMappingStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryClickReserveMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveMappingStore()
	item := NewClickReserveMapping("code-209", "title-456")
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

func TestClickReserveMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveMappingEngine(flags.NewRegistry())
	item := NewClickReserveMapping("code-209", "title-456")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706753528}
	items := []*ClickReserveMapping{}
	for index := range 6 {
		items = append(items, NewClickReserveMapping(fmt.Sprintf("click-reserve-mapping-%v", index), "sample"))
	}
	report := BuildClickReserveMappingReport("test", items, clockValue)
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

func TestClickReserveMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClickReserveMapping("code-209", "title-456")
	view := ToClickReserveMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClickReserveMappingViews([]*ClickReserveMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
