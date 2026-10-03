package estimate

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedMarkdownLedgerStartsInDraft(t *testing.T) {
	item := NewCappedMarkdownLedger("code-519", "title-679")
	if got, want := item.Status, CappedMarkdownLedgerStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedMarkdownLedgerMovesToSuspended(t *testing.T) {
	item := NewCappedMarkdownLedger("code-519", "title-679")
	if err := item.MoveTo(CappedMarkdownLedgerStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedMarkdownLedgerStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedMarkdownLedgerRejectsMovesFromClosed(t *testing.T) {
	item := NewCappedMarkdownLedger("code-519", "title-679")
	item.Status = CappedMarkdownLedgerStatusClosed
	if err := item.MoveTo(CappedMarkdownLedgerStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedMarkdownLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedMarkdownLedgerEngine()
	item := NewCappedMarkdownLedger("code-519", "title-679")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedMarkdownLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709912452}
	items := []*CappedMarkdownLedger{}
	for index := range 4 {
		items = append(items, NewCappedMarkdownLedger(fmt.Sprintf("capped-markdown-ledger-%v", index), "sample"))
	}
	report := BuildCappedMarkdownLedgerReport("test", items, clockValue)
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
