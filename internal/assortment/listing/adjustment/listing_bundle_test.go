package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingBundleStartsInOpen(t *testing.T) {
	item := NewListingBundle("code-772", "label-581")
	if got, want := item.Status, ListingBundleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingBundleMovesToResolved(t *testing.T) {
	item := NewListingBundle("code-772", "label-581")
	if err := item.MoveTo(ListingBundleStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingBundleStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingBundleRejectsMovesFromArchived(t *testing.T) {
	item := NewListingBundle("code-772", "label-581")
	item.Status = ListingBundleStatusArchived
	if err := item.MoveTo(ListingBundleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryListingBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingBundleStore()
	item := NewListingBundle("code-772", "label-581")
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

func TestListingBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702117371}
	items := []*ListingBundle{}
	for index := range 3 {
		items = append(items, NewListingBundle(fmt.Sprintf("listing-bundle-%v", index), "sample"))
	}
	report := BuildListingBundleReport("test", items, clockValue)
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
