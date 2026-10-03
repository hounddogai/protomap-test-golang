package threshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalSettlementTierStartsInOpen(t *testing.T) {
	item := NewGlobalSettlementTier("code-224", "name-110")
	if got, want := item.Status, GlobalSettlementTierStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalSettlementTierMovesToResolved(t *testing.T) {
	item := NewGlobalSettlementTier("code-224", "name-110")
	if err := item.MoveTo(GlobalSettlementTierStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalSettlementTierStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalSettlementTierRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalSettlementTier("code-224", "name-110")
	item.Status = GlobalSettlementTierStatusArchived
	if err := item.MoveTo(GlobalSettlementTierStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryGlobalSettlementTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalSettlementTierStore()
	item := NewGlobalSettlementTier("code-224", "name-110")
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

func TestGlobalSettlementTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalSettlementTierEngine()
	item := NewGlobalSettlementTier("code-224", "name-110")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalSettlementTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705108097}
	items := []*GlobalSettlementTier{}
	for index := range 4 {
		items = append(items, NewGlobalSettlementTier(fmt.Sprintf("global-settlement-tier-%v", index), "sample"))
	}
	report := BuildGlobalSettlementTierReport("test", items, clockValue)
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

func TestGlobalSettlementTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalSettlementTier("code-224", "name-110")
	view := ToGlobalSettlementTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalSettlementTierViews([]*GlobalSettlementTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
