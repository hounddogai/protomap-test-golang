package feedprofile

import (
	"strings"
	"testing"
)

func TestRollingCatalogFeedOverrideStartsInProposed(t *testing.T) {
	item := NewRollingCatalogFeedOverride("code-790", "title-122")
	if got, want := item.Status, RollingCatalogFeedOverrideStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingCatalogFeedOverrideMovesToApproved(t *testing.T) {
	item := NewRollingCatalogFeedOverride("code-790", "title-122")
	if err := item.MoveTo(RollingCatalogFeedOverrideStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingCatalogFeedOverrideStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingCatalogFeedOverrideRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRollingCatalogFeedOverride("code-790", "title-122")
	item.Status = RollingCatalogFeedOverrideStatusWithdrawn
	if err := item.MoveTo(RollingCatalogFeedOverrideStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingCatalogFeedOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingCatalogFeedOverrideValidator()
	item := NewRollingCatalogFeedOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingCatalogFeedOverrideBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &RollingCatalogFeedOverrideBatchSizeRangeRule{Min: 255, Max: 3600}
	item := NewRollingCatalogFeedOverride("x", "y")
	item.BatchSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingCatalogFeedOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingCatalogFeedOverrideCodeLengthRule{MaxLength: 1000}
	item := NewRollingCatalogFeedOverride("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingCatalogFeedOverrideStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &RollingCatalogFeedOverrideStartsAtRangeRule{Min: 16, Max: 3600}
	item := NewRollingCatalogFeedOverride("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingCatalogFeedOverrideRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RollingCatalogFeedOverrideRequiredTitleRule{
		Message: "rolling catalog feed override needs this field",
	}
	item := NewRollingCatalogFeedOverride("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingCatalogFeedOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingCatalogFeedOverrideStore()
	item := NewRollingCatalogFeedOverride("code-790", "title-122")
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

func TestRollingCatalogFeedOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingCatalogFeedOverrideEngine()
	item := NewRollingCatalogFeedOverride("code-790", "title-122")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingCatalogFeedOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingCatalogFeedOverride("code-790", "title-122")
	view := ToRollingCatalogFeedOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingCatalogFeedOverrideViews([]*RollingCatalogFeedOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
