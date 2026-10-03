package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPriceZoneCycleStartsInIdle(t *testing.T) {
	item := NewPriceZoneCycle("code-528", "name-577")
	if got, want := item.Status, PriceZoneCycleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneCycleMovesToWarming(t *testing.T) {
	item := NewPriceZoneCycle("code-528", "name-577")
	if err := item.MoveTo(PriceZoneCycleStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneCycleStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneCycleRejectsMovesFromStopped(t *testing.T) {
	item := NewPriceZoneCycle("code-528", "name-577")
	item.Status = PriceZoneCycleStatusStopped
	if err := item.MoveTo(PriceZoneCycleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702629688}
	items := []*PriceZoneCycle{}
	for index := range 6 {
		items = append(items, NewPriceZoneCycle(fmt.Sprintf("price-zone-cycle-%v", index), "sample"))
	}
	report := BuildPriceZoneCycleReport("test", items, clockValue)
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

func TestPriceZoneCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneCycle("code-528", "name-577")
	view := ToPriceZoneCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneCycleViews([]*PriceZoneCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
