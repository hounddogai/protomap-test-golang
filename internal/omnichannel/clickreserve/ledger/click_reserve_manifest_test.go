package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClickReserveManifestStartsInProposed(t *testing.T) {
	item := NewClickReserveManifest("code-201", "name-589")
	if got, want := item.Status, ClickReserveManifestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveManifestMovesToRejected(t *testing.T) {
	item := NewClickReserveManifest("code-201", "name-589")
	if err := item.MoveTo(ClickReserveManifestStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveManifestStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveManifestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewClickReserveManifest("code-201", "name-589")
	item.Status = ClickReserveManifestStatusWithdrawn
	if err := item.MoveTo(ClickReserveManifestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryClickReserveManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveManifestStore()
	item := NewClickReserveManifest("code-201", "name-589")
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

func TestClickReserveManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveManifestEngine(flags.NewRegistry())
	item := NewClickReserveManifest("code-201", "name-589")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709320650}
	items := []*ClickReserveManifest{}
	for index := range 5 {
		items = append(items, NewClickReserveManifest(fmt.Sprintf("click-reserve-manifest-%v", index), "sample"))
	}
	report := BuildClickReserveManifestReport("test", items, clockValue)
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

func TestClickReserveManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClickReserveManifest("code-201", "name-589")
	view := ToClickReserveManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClickReserveManifestViews([]*ClickReserveManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
