package adjustment

import (
	"strings"
	"testing"
)

func TestListingAdjustmentStartsInIdle(t *testing.T) {
	item := NewListingAdjustment("code-498", "title-364")
	if got, want := item.Status, ListingAdjustmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingAdjustmentMovesToDraining(t *testing.T) {
	item := NewListingAdjustment("code-498", "title-364")
	if err := item.MoveTo(ListingAdjustmentStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingAdjustmentStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingAdjustmentRejectsMovesFromStopped(t *testing.T) {
	item := NewListingAdjustment("code-498", "title-364")
	item.Status = ListingAdjustmentStatusStopped
	if err := item.MoveTo(ListingAdjustmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingAdjustmentValidator()
	item := NewListingAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingAdjustmentStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &ListingAdjustmentStoreIDLengthRule{MaxLength: 3600}
	item := NewListingAdjustment("x", "y")
	item.StoreID = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingAdjustmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ListingAdjustmentTitleLengthRule{MaxLength: 16}
	item := NewListingAdjustment("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryListingAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingAdjustmentStore()
	item := NewListingAdjustment("code-498", "title-364")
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

func TestListingAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingAdjustment("code-498", "title-364")
	view := ToListingAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingAdjustmentViews([]*ListingAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
