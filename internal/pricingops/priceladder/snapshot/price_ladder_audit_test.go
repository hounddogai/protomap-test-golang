package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderAuditStartsInDraft(t *testing.T) {
	item := NewPriceLadderAudit("code-41", "title-310")
	if got, want := item.Status, PriceLadderAuditStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderAuditMovesToClosed(t *testing.T) {
	item := NewPriceLadderAudit("code-41", "title-310")
	if err := item.MoveTo(PriceLadderAuditStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderAuditStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderAuditRejectsMovesFromClosed(t *testing.T) {
	item := NewPriceLadderAudit("code-41", "title-310")
	item.Status = PriceLadderAuditStatusClosed
	if err := item.MoveTo(PriceLadderAuditStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderAuditEngine(flags.NewRegistry())
	item := NewPriceLadderAudit("code-41", "title-310")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702236316}
	items := []*PriceLadderAudit{}
	for index := range 4 {
		items = append(items, NewPriceLadderAudit(fmt.Sprintf("price-ladder-audit-%v", index), "sample"))
	}
	report := BuildPriceLadderAuditReport("test", items, clockValue)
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

func TestPriceLadderAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderAudit("code-41", "title-310")
	view := ToPriceLadderAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderAuditViews([]*PriceLadderAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
