package adjustment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPayoutHoldAdjustmentStartsInIdle(t *testing.T) {
	item := NewPayoutHoldAdjustment("code-148", "name-540")
	if got, want := item.Status, PayoutHoldAdjustmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldAdjustmentMovesToWarming(t *testing.T) {
	item := NewPayoutHoldAdjustment("code-148", "name-540")
	if err := item.MoveTo(PayoutHoldAdjustmentStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldAdjustmentStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldAdjustmentRejectsMovesFromStopped(t *testing.T) {
	item := NewPayoutHoldAdjustment("code-148", "name-540")
	item.Status = PayoutHoldAdjustmentStatusStopped
	if err := item.MoveTo(PayoutHoldAdjustmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPayoutHoldAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldAdjustmentStore()
	item := NewPayoutHoldAdjustment("code-148", "name-540")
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

func TestPayoutHoldAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldAdjustmentEngine(flags.NewRegistry())
	item := NewPayoutHoldAdjustment("code-148", "name-540")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldAdjustment("code-148", "name-540")
	view := ToPayoutHoldAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldAdjustmentViews([]*PayoutHoldAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
