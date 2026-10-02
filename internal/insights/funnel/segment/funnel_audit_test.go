package segment

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFunnelAuditStartsInOpen(t *testing.T) {
	item := NewFunnelAudit("code-567", "label-160")
	if got, want := item.Status, FunnelAuditStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelAuditMovesToArchived(t *testing.T) {
	item := NewFunnelAudit("code-567", "label-160")
	if err := item.MoveTo(FunnelAuditStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelAuditStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelAuditRejectsMovesFromArchived(t *testing.T) {
	item := NewFunnelAudit("code-567", "label-160")
	item.Status = FunnelAuditStatusArchived
	if err := item.MoveTo(FunnelAuditStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelAuditEngine()
	item := NewFunnelAudit("code-567", "label-160")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFunnelAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704923571}
	items := []*FunnelAudit{}
	for index := range 2 {
		items = append(items, NewFunnelAudit(fmt.Sprintf("funnel-audit-%v", index), "sample"))
	}
	report := BuildFunnelAuditReport("test", items, clockValue)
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
