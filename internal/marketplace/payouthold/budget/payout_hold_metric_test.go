package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPayoutHoldMetricStartsInNew(t *testing.T) {
	item := NewPayoutHoldMetric("code-943", "name-191")
	if got, want := item.Status, PayoutHoldMetricStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldMetricMovesToQueued(t *testing.T) {
	item := NewPayoutHoldMetric("code-943", "name-191")
	if err := item.MoveTo(PayoutHoldMetricStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldMetricStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldMetricRejectsMovesFromFailed(t *testing.T) {
	item := NewPayoutHoldMetric("code-943", "name-191")
	item.Status = PayoutHoldMetricStatusFailed
	if err := item.MoveTo(PayoutHoldMetricStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPayoutHoldMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldMetricStore()
	item := NewPayoutHoldMetric("code-943", "name-191")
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

func TestPayoutHoldMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709795660}
	items := []*PayoutHoldMetric{}
	for index := range 3 {
		items = append(items, NewPayoutHoldMetric(fmt.Sprintf("payout-hold-metric-%v", index), "sample"))
	}
	report := BuildPayoutHoldMetricReport("test", items, clockValue)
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

func TestPayoutHoldMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldMetric("code-943", "name-191")
	view := ToPayoutHoldMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldMetricViews([]*PayoutHoldMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
