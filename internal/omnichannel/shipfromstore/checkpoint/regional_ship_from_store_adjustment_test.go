package checkpoint

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalShipFromStoreAdjustmentStartsInRequested(t *testing.T) {
	item := NewRegionalShipFromStoreAdjustment("code-427", "label-880")
	if got, want := item.Status, RegionalShipFromStoreAdjustmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalShipFromStoreAdjustmentMovesToRevoked(t *testing.T) {
	item := NewRegionalShipFromStoreAdjustment("code-427", "label-880")
	if err := item.MoveTo(RegionalShipFromStoreAdjustmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalShipFromStoreAdjustmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalShipFromStoreAdjustmentRejectsMovesFromExpired(t *testing.T) {
	item := NewRegionalShipFromStoreAdjustment("code-427", "label-880")
	item.Status = RegionalShipFromStoreAdjustmentStatusExpired
	if err := item.MoveTo(RegionalShipFromStoreAdjustmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalShipFromStoreAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalShipFromStoreAdjustmentEngine(flags.NewRegistry())
	item := NewRegionalShipFromStoreAdjustment("code-427", "label-880")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalShipFromStoreAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalShipFromStoreAdjustment("code-427", "label-880")
	view := ToRegionalShipFromStoreAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalShipFromStoreAdjustmentViews([]*RegionalShipFromStoreAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
