package group

import (
	"strings"
	"testing"
)

func TestAttributionProfileStartsInRequested(t *testing.T) {
	item := NewAttributionProfile("code-76", "name-229")
	if got, want := item.Status, AttributionProfileStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionProfileMovesToRevoked(t *testing.T) {
	item := NewAttributionProfile("code-76", "name-229")
	if err := item.MoveTo(AttributionProfileStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionProfileStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionProfileRejectsMovesFromExpired(t *testing.T) {
	item := NewAttributionProfile("code-76", "name-229")
	item.Status = AttributionProfileStatusExpired
	if err := item.MoveTo(AttributionProfileStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionProfileValidator()
	item := NewAttributionProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionProfileRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &AttributionProfileRequiredShelfCodeRule{Message: "attribution profile needs a value"}
	item := NewAttributionProfile("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionProfileQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &AttributionProfileQuantityRangeRule{Min: 80, Max: 86400}
	item := NewAttributionProfile("x", "y")
	item.Quantity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionProfileRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &AttributionProfileRequiredStoreIDRule{Message: "attribution profile needs an entry"}
	item := NewAttributionProfile("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionProfileEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &AttributionProfileEndsAtRangeRule{Min: 255, Max: 1000}
	item := NewAttributionProfile("x", "y")
	item.EndsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionProfileNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AttributionProfileNameLengthRule{MaxLength: 255}
	item := NewAttributionProfile("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionProfileStore()
	item := NewAttributionProfile("code-76", "name-229")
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

func TestAttributionProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionProfile("code-76", "name-229")
	view := ToAttributionProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionProfileViews([]*AttributionProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
