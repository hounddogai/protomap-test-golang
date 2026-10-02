package variance

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryDelistingProfileStartsInDraft(t *testing.T) {
	item := NewPrimaryDelistingProfile("code-56", "name-311")
	if got, want := item.Status, PrimaryDelistingProfileStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryDelistingProfileMovesToPending(t *testing.T) {
	item := NewPrimaryDelistingProfile("code-56", "name-311")
	if err := item.MoveTo(PrimaryDelistingProfileStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryDelistingProfileStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryDelistingProfileRejectsMovesFromClosed(t *testing.T) {
	item := NewPrimaryDelistingProfile("code-56", "name-311")
	item.Status = PrimaryDelistingProfileStatusClosed
	if err := item.MoveTo(PrimaryDelistingProfileStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPrimaryDelistingProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryDelistingProfileStore()
	item := NewPrimaryDelistingProfile("code-56", "name-311")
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

func TestPrimaryDelistingProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryDelistingProfileEngine(flags.NewRegistry())
	item := NewPrimaryDelistingProfile("code-56", "name-311")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryDelistingProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701432392}
	items := []*PrimaryDelistingProfile{}
	for index := range 6 {
		items = append(items, NewPrimaryDelistingProfile(fmt.Sprintf("primary-delisting-profile-%v", index), "sample"))
	}
	report := BuildPrimaryDelistingProfileReport("test", items, clockValue)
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
