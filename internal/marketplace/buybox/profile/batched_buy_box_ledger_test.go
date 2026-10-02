package profile

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedBuyBoxLedgerStartsInPlanned(t *testing.T) {
	item := NewBatchedBuyBoxLedger("code-970", "label-387")
	if got, want := item.Status, BatchedBuyBoxLedgerStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedBuyBoxLedgerMovesToCompleted(t *testing.T) {
	item := NewBatchedBuyBoxLedger("code-970", "label-387")
	if err := item.MoveTo(BatchedBuyBoxLedgerStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedBuyBoxLedgerStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedBuyBoxLedgerRejectsMovesFromCancelled(t *testing.T) {
	item := NewBatchedBuyBoxLedger("code-970", "label-387")
	item.Status = BatchedBuyBoxLedgerStatusCancelled
	if err := item.MoveTo(BatchedBuyBoxLedgerStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBatchedBuyBoxLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedBuyBoxLedgerStore()
	item := NewBatchedBuyBoxLedger("code-970", "label-387")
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

func TestBatchedBuyBoxLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702485180}
	items := []*BatchedBuyBoxLedger{}
	for index := range 5 {
		items = append(items, NewBatchedBuyBoxLedger(fmt.Sprintf("batched-buy-box-ledger-%v", index), "sample"))
	}
	report := BuildBatchedBuyBoxLedgerReport("test", items, clockValue)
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
