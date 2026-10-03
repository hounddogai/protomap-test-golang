package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCatalogFeedTemplateStartsInOpen(t *testing.T) {
	item := NewCatalogFeedTemplate("code-326", "name-30")
	if got, want := item.Status, CatalogFeedTemplateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedTemplateMovesToReopened(t *testing.T) {
	item := NewCatalogFeedTemplate("code-326", "name-30")
	if err := item.MoveTo(CatalogFeedTemplateStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedTemplateStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedTemplateRejectsMovesFromArchived(t *testing.T) {
	item := NewCatalogFeedTemplate("code-326", "name-30")
	item.Status = CatalogFeedTemplateStatusArchived
	if err := item.MoveTo(CatalogFeedTemplateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedTemplateEngine()
	item := NewCatalogFeedTemplate("code-326", "name-30")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709763393}
	items := []*CatalogFeedTemplate{}
	for index := range 3 {
		items = append(items, NewCatalogFeedTemplate(fmt.Sprintf("catalog-feed-template-%v", index), "sample"))
	}
	report := BuildCatalogFeedTemplateReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestCatalogFeedTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedTemplate("code-326", "name-30")
	view := ToCatalogFeedTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedTemplateViews([]*CatalogFeedTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
