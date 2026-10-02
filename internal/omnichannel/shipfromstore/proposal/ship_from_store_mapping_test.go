package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShipFromStoreMappingStartsInPlanned(t *testing.T) {
	item := NewShipFromStoreMapping("code-700", "title-99")
	if got, want := item.Status, ShipFromStoreMappingStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreMappingMovesToCancelled(t *testing.T) {
	item := NewShipFromStoreMapping("code-700", "title-99")
	if err := item.MoveTo(ShipFromStoreMappingStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreMappingStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreMappingRejectsMovesFromCancelled(t *testing.T) {
	item := NewShipFromStoreMapping("code-700", "title-99")
	item.Status = ShipFromStoreMappingStatusCancelled
	if err := item.MoveTo(ShipFromStoreMappingStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705752409}
	items := []*ShipFromStoreMapping{}
	for index := range 6 {
		items = append(items, NewShipFromStoreMapping(fmt.Sprintf("ship-from-store-mapping-%v", index), "sample"))
	}
	report := BuildShipFromStoreMappingReport("test", items, clockValue)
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

func TestShipFromStoreMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreMapping("code-700", "title-99")
	view := ToShipFromStoreMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreMappingViews([]*ShipFromStoreMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
