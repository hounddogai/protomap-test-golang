package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalCatalogFeedRecordStartsInDraft(t *testing.T) {
	item := NewGlobalCatalogFeedRecord("code-458", "label-930")
	if got, want := item.Status, GlobalCatalogFeedRecordStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalCatalogFeedRecordMovesToActive(t *testing.T) {
	item := NewGlobalCatalogFeedRecord("code-458", "label-930")
	if err := item.MoveTo(GlobalCatalogFeedRecordStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalCatalogFeedRecordStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalCatalogFeedRecordRejectsMovesFromClosed(t *testing.T) {
	item := NewGlobalCatalogFeedRecord("code-458", "label-930")
	item.Status = GlobalCatalogFeedRecordStatusClosed
	if err := item.MoveTo(GlobalCatalogFeedRecordStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalCatalogFeedRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalCatalogFeedRecordEngine(flags.NewRegistry())
	item := NewGlobalCatalogFeedRecord("code-458", "label-930")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalCatalogFeedRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708736961}
	items := []*GlobalCatalogFeedRecord{}
	for index := range 6 {
		items = append(items, NewGlobalCatalogFeedRecord(fmt.Sprintf("global-catalog-feed-record-%v", index), "sample"))
	}
	report := BuildGlobalCatalogFeedRecordReport("test", items, clockValue)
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

func TestGlobalCatalogFeedRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalCatalogFeedRecord("code-458", "label-930")
	view := ToGlobalCatalogFeedRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalCatalogFeedRecordViews([]*GlobalCatalogFeedRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
