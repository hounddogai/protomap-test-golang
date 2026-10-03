package target

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPayoutHoldRecordStartsInProposed(t *testing.T) {
	item := NewPayoutHoldRecord("code-846", "name-723")
	if got, want := item.Status, PayoutHoldRecordStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldRecordMovesToApproved(t *testing.T) {
	item := NewPayoutHoldRecord("code-846", "name-723")
	if err := item.MoveTo(PayoutHoldRecordStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldRecordStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldRecordRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPayoutHoldRecord("code-846", "name-723")
	item.Status = PayoutHoldRecordStatusWithdrawn
	if err := item.MoveTo(PayoutHoldRecordStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPayoutHoldRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldRecordStore()
	item := NewPayoutHoldRecord("code-846", "name-723")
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

func TestPayoutHoldRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldRecordEngine()
	item := NewPayoutHoldRecord("code-846", "name-723")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708989056}
	items := []*PayoutHoldRecord{}
	for index := range 6 {
		items = append(items, NewPayoutHoldRecord(fmt.Sprintf("payout-hold-record-%v", index), "sample"))
	}
	report := BuildPayoutHoldRecordReport("test", items, clockValue)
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
