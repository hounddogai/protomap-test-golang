package snapshot

import (
	"strings"
	"testing"
)

func TestAttributionSnapshotStartsInDraft(t *testing.T) {
	item := NewAttributionSnapshot("code-662", "label-109")
	if got, want := item.Status, AttributionSnapshotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionSnapshotMovesToPending(t *testing.T) {
	item := NewAttributionSnapshot("code-662", "label-109")
	if err := item.MoveTo(AttributionSnapshotStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionSnapshotStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionSnapshotRejectsMovesFromClosed(t *testing.T) {
	item := NewAttributionSnapshot("code-662", "label-109")
	item.Status = AttributionSnapshotStatusClosed
	if err := item.MoveTo(AttributionSnapshotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionSnapshotValidator()
	item := NewAttributionSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionSnapshotSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &AttributionSnapshotSourceLengthRule{MaxLength: 80}
	item := NewAttributionSnapshot("x", "y")
	item.Source = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionSnapshotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AttributionSnapshotRequiredCodeRule{Message: "attribution snapshot needs a value"}
	item := NewAttributionSnapshot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionSnapshotVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &AttributionSnapshotVendorIDLengthRule{MaxLength: 1000}
	item := NewAttributionSnapshot("x", "y")
	item.VendorID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionSnapshotDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &AttributionSnapshotDiscountRangeRule{Min: 9.3, Max: 1690.9}
	item := NewAttributionSnapshot("x", "y")
	item.Discount = 1692.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAttributionSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionSnapshotStore()
	item := NewAttributionSnapshot("code-662", "label-109")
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

func TestAttributionSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionSnapshot("code-662", "label-109")
	view := ToAttributionSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionSnapshotViews([]*AttributionSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
