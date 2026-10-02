package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalLocalizationManifestStartsInOpen(t *testing.T) {
	item := NewRegionalLocalizationManifest("code-169", "title-936")
	if got, want := item.Status, RegionalLocalizationManifestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalLocalizationManifestMovesToResolved(t *testing.T) {
	item := NewRegionalLocalizationManifest("code-169", "title-936")
	if err := item.MoveTo(RegionalLocalizationManifestStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalLocalizationManifestStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalLocalizationManifestRejectsMovesFromArchived(t *testing.T) {
	item := NewRegionalLocalizationManifest("code-169", "title-936")
	item.Status = RegionalLocalizationManifestStatusArchived
	if err := item.MoveTo(RegionalLocalizationManifestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalLocalizationManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalLocalizationManifestStore()
	item := NewRegionalLocalizationManifest("code-169", "title-936")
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

func TestRegionalLocalizationManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalLocalizationManifestEngine()
	item := NewRegionalLocalizationManifest("code-169", "title-936")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalLocalizationManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703492392}
	items := []*RegionalLocalizationManifest{}
	for index := range 2 {
		items = append(items, NewRegionalLocalizationManifest(fmt.Sprintf("regional-localization-manifest-%v", index), "sample"))
	}
	report := BuildRegionalLocalizationManifestReport("test", items, clockValue)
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

func TestRegionalLocalizationManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalLocalizationManifest("code-169", "title-936")
	view := ToRegionalLocalizationManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalLocalizationManifestViews([]*RegionalLocalizationManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
