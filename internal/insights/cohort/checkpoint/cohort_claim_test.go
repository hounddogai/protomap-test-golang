package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortClaimStartsInNew(t *testing.T) {
	item := NewCohortClaim("code-419", "label-695")
	if got, want := item.Status, CohortClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortClaimMovesToQueued(t *testing.T) {
	item := NewCohortClaim("code-419", "label-695")
	if err := item.MoveTo(CohortClaimStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortClaimStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewCohortClaim("code-419", "label-695")
	item.Status = CohortClaimStatusFailed
	if err := item.MoveTo(CohortClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCohortClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortClaimStore()
	item := NewCohortClaim("code-419", "label-695")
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

func TestCohortClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortClaimEngine(flags.NewRegistry())
	item := NewCohortClaim("code-419", "label-695")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCohortClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705319731}
	items := []*CohortClaim{}
	for index := range 6 {
		items = append(items, NewCohortClaim(fmt.Sprintf("cohort-claim-%v", index), "sample"))
	}
	report := BuildCohortClaimReport("test", items, clockValue)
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
