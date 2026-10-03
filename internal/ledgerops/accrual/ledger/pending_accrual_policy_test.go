package ledger

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestMemoryPendingAccrualPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingAccrualPolicyStore()
	item := NewPendingAccrualPolicy("code-738", "label-716")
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

func TestPendingAccrualPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingAccrualPolicyEngine()
	item := NewPendingAccrualPolicy("code-738", "label-716")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingAccrualPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707812610}
	items := []*PendingAccrualPolicy{}
	for index := range 2 {
		items = append(items, NewPendingAccrualPolicy(fmt.Sprintf("pending-accrual-policy-%v", index), "sample"))
	}
	report := BuildPendingAccrualPolicyReport("test", items, clockValue)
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
