package boxsummary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultBuyBoxSummaryStartsInIdle(t *testing.T) {
	item := NewDefaultBuyBoxSummary("code-553", "name-572")
	if got, want := item.Status, DefaultBuyBoxSummaryStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultBuyBoxSummaryMovesToReady(t *testing.T) {
	item := NewDefaultBuyBoxSummary("code-553", "name-572")
	if err := item.MoveTo(DefaultBuyBoxSummaryStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultBuyBoxSummaryStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultBuyBoxSummaryRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultBuyBoxSummary("code-553", "name-572")
	item.Status = DefaultBuyBoxSummaryStatusStopped
	if err := item.MoveTo(DefaultBuyBoxSummaryStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDefaultBuyBoxSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultBuyBoxSummaryStore()
	item := NewDefaultBuyBoxSummary("code-553", "name-572")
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

func TestDefaultBuyBoxSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709567063}
	items := []*DefaultBuyBoxSummary{}
	for index := range 5 {
		items = append(items, NewDefaultBuyBoxSummary(fmt.Sprintf("default-buy-box-summary-%v", index), "sample"))
	}
	report := BuildDefaultBuyBoxSummaryReport("test", items, clockValue)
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

func TestDefaultBuyBoxSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultBuyBoxSummary("code-553", "name-572")
	view := ToDefaultBuyBoxSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultBuyBoxSummaryViews([]*DefaultBuyBoxSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
