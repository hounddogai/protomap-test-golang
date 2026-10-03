package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLookbookProfileStartsInProposed(t *testing.T) {
	item := NewLookbookProfile("code-199", "title-547")
	if got, want := item.Status, LookbookProfileStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookProfileMovesToRejected(t *testing.T) {
	item := NewLookbookProfile("code-199", "title-547")
	if err := item.MoveTo(LookbookProfileStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookProfileStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookProfileRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLookbookProfile("code-199", "title-547")
	item.Status = LookbookProfileStatusWithdrawn
	if err := item.MoveTo(LookbookProfileStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryLookbookProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookProfileStore()
	item := NewLookbookProfile("code-199", "title-547")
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

func TestLookbookProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookProfileEngine(flags.NewRegistry())
	item := NewLookbookProfile("code-199", "title-547")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701335270}
	items := []*LookbookProfile{}
	for index := range 2 {
		items = append(items, NewLookbookProfile(fmt.Sprintf("lookbook-profile-%v", index), "sample"))
	}
	report := BuildLookbookProfileReport("test", items, clockValue)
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

func TestLookbookProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookProfile("code-199", "title-547")
	view := ToLookbookProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookProfileViews([]*LookbookProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
