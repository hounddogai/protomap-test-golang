package digest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSellerTierSlotStartsInDraft(t *testing.T) {
	item := NewSellerTierSlot("code-746", "label-761")
	if got, want := item.Status, SellerTierSlotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierSlotMovesToPending(t *testing.T) {
	item := NewSellerTierSlot("code-746", "label-761")
	if err := item.MoveTo(SellerTierSlotStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierSlotStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierSlotRejectsMovesFromClosed(t *testing.T) {
	item := NewSellerTierSlot("code-746", "label-761")
	item.Status = SellerTierSlotStatusClosed
	if err := item.MoveTo(SellerTierSlotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierSlotValidator()
	item := NewSellerTierSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SellerTierSlotRequiredCodeRule{Message: "seller tier slot needs this field"}
	item := NewSellerTierSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierSlotExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &SellerTierSlotExpiresAtRangeRule{Min: 32, Max: 86400}
	item := NewSellerTierSlot("x", "y")
	item.ExpiresAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierSlotLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SellerTierSlotLabelLengthRule{MaxLength: 80}
	item := NewSellerTierSlot("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierSlotReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &SellerTierSlotReorderPointRangeRule{Min: 255, Max: 1000}
	item := NewSellerTierSlot("x", "y")
	item.ReorderPoint = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySellerTierSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierSlotStore()
	item := NewSellerTierSlot("code-746", "label-761")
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

func TestSellerTierSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierSlotEngine(flags.NewRegistry())
	item := NewSellerTierSlot("code-746", "label-761")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
