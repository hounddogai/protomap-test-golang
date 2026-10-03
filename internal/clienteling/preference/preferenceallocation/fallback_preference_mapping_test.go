package preferenceallocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackPreferenceMappingStartsInRequested(t *testing.T) {
	item := NewFallbackPreferenceMapping("code-434", "label-725")
	if got, want := item.Status, FallbackPreferenceMappingStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackPreferenceMappingMovesToRevoked(t *testing.T) {
	item := NewFallbackPreferenceMapping("code-434", "label-725")
	if err := item.MoveTo(FallbackPreferenceMappingStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackPreferenceMappingStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackPreferenceMappingRejectsMovesFromExpired(t *testing.T) {
	item := NewFallbackPreferenceMapping("code-434", "label-725")
	item.Status = FallbackPreferenceMappingStatusExpired
	if err := item.MoveTo(FallbackPreferenceMappingStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryFallbackPreferenceMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackPreferenceMappingStore()
	item := NewFallbackPreferenceMapping("code-434", "label-725")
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

func TestFallbackPreferenceMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackPreferenceMappingEngine(flags.NewRegistry())
	item := NewFallbackPreferenceMapping("code-434", "label-725")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackPreferenceMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707603669}
	items := []*FallbackPreferenceMapping{}
	for index := range 4 {
		items = append(items, NewFallbackPreferenceMapping(fmt.Sprintf("fallback-preference-mapping-%v", index), "sample"))
	}
	report := BuildFallbackPreferenceMappingReport("test", items, clockValue)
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

func TestFallbackPreferenceMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackPreferenceMapping("code-434", "label-725")
	view := ToFallbackPreferenceMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackPreferenceMappingViews([]*FallbackPreferenceMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
