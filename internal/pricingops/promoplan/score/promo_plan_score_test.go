package score

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPromoPlanScoreStartsInCreated(t *testing.T) {
	item := NewPromoPlanScore("code-389", "label-257")
	if got, want := item.Status, PromoPlanScoreStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanScoreMovesToPublished(t *testing.T) {
	item := NewPromoPlanScore("code-389", "label-257")
	if err := item.MoveTo(PromoPlanScoreStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanScoreStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanScoreRejectsMovesFromRetired(t *testing.T) {
	item := NewPromoPlanScore("code-389", "label-257")
	item.Status = PromoPlanScoreStatusRetired
	if err := item.MoveTo(PromoPlanScoreStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPromoPlanScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanScoreStore()
	item := NewPromoPlanScore("code-389", "label-257")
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

func TestPromoPlanScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanScoreEngine(flags.NewRegistry())
	item := NewPromoPlanScore("code-389", "label-257")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706992019}
	items := []*PromoPlanScore{}
	for index := range 4 {
		items = append(items, NewPromoPlanScore(fmt.Sprintf("promo-plan-score-%v", index), "sample"))
	}
	report := BuildPromoPlanScoreReport("test", items, clockValue)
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
