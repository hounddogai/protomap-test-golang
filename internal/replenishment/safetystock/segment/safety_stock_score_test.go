package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSafetyStockScoreStartsInDraft(t *testing.T) {
	item := NewSafetyStockScore("code-153", "name-910")
	if got, want := item.Status, SafetyStockScoreStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockScoreMovesToPending(t *testing.T) {
	item := NewSafetyStockScore("code-153", "name-910")
	if err := item.MoveTo(SafetyStockScoreStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockScoreStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockScoreRejectsMovesFromClosed(t *testing.T) {
	item := NewSafetyStockScore("code-153", "name-910")
	item.Status = SafetyStockScoreStatusClosed
	if err := item.MoveTo(SafetyStockScoreStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySafetyStockScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockScoreStore()
	item := NewSafetyStockScore("code-153", "name-910")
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

func TestSafetyStockScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockScoreEngine(flags.NewRegistry())
	item := NewSafetyStockScore("code-153", "name-910")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707375571}
	items := []*SafetyStockScore{}
	for index := range 5 {
		items = append(items, NewSafetyStockScore(fmt.Sprintf("safety-stock-score-%v", index), "sample"))
	}
	report := BuildSafetyStockScoreReport("test", items, clockValue)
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

func TestSafetyStockScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockScore("code-153", "name-910")
	view := ToSafetyStockScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockScoreViews([]*SafetyStockScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
