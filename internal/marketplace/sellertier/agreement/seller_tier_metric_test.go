package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSellerTierMetricStartsInNew(t *testing.T) {
	item := NewSellerTierMetric("code-182", "name-962")
	if got, want := item.Status, SellerTierMetricStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierMetricMovesToDone(t *testing.T) {
	item := NewSellerTierMetric("code-182", "name-962")
	if err := item.MoveTo(SellerTierMetricStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierMetricStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierMetricRejectsMovesFromFailed(t *testing.T) {
	item := NewSellerTierMetric("code-182", "name-962")
	item.Status = SellerTierMetricStatusFailed
	if err := item.MoveTo(SellerTierMetricStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySellerTierMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierMetricStore()
	item := NewSellerTierMetric("code-182", "name-962")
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

func TestSellerTierMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709146841}
	items := []*SellerTierMetric{}
	for index := range 4 {
		items = append(items, NewSellerTierMetric(fmt.Sprintf("seller-tier-metric-%v", index), "sample"))
	}
	report := BuildSellerTierMetricReport("test", items, clockValue)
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

func TestSellerTierMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierMetric("code-182", "name-962")
	view := ToSellerTierMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierMetricViews([]*SellerTierMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
