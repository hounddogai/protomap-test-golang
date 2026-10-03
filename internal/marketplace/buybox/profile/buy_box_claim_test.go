package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBuyBoxClaimStartsInNew(t *testing.T) {
	item := NewBuyBoxClaim("code-390", "label-253")
	if got, want := item.Status, BuyBoxClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxClaimMovesToDone(t *testing.T) {
	item := NewBuyBoxClaim("code-390", "label-253")
	if err := item.MoveTo(BuyBoxClaimStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxClaimStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewBuyBoxClaim("code-390", "label-253")
	item.Status = BuyBoxClaimStatusFailed
	if err := item.MoveTo(BuyBoxClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBuyBoxClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxClaimStore()
	item := NewBuyBoxClaim("code-390", "label-253")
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

func TestBuyBoxClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBuyBoxClaimEngine(flags.NewRegistry())
	item := NewBuyBoxClaim("code-390", "label-253")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBuyBoxClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxClaim("code-390", "label-253")
	view := ToBuyBoxClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxClaimViews([]*BuyBoxClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
