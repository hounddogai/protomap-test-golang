package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDisputeManifestStartsInDraft(t *testing.T) {
	item := NewDisputeManifest("code-941", "title-95")
	if got, want := item.Status, DisputeManifestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeManifestMovesToPending(t *testing.T) {
	item := NewDisputeManifest("code-941", "title-95")
	if err := item.MoveTo(DisputeManifestStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeManifestStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeManifestRejectsMovesFromClosed(t *testing.T) {
	item := NewDisputeManifest("code-941", "title-95")
	item.Status = DisputeManifestStatusClosed
	if err := item.MoveTo(DisputeManifestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDisputeManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeManifestStore()
	item := NewDisputeManifest("code-941", "title-95")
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

func TestDisputeManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707080509}
	items := []*DisputeManifest{}
	for index := range 2 {
		items = append(items, NewDisputeManifest(fmt.Sprintf("dispute-manifest-%v", index), "sample"))
	}
	report := BuildDisputeManifestReport("test", items, clockValue)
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
