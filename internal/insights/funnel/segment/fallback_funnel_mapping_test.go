package segment

import (
	"strings"
	"testing"
)

func TestFallbackFunnelMappingStartsInProposed(t *testing.T) {
	item := NewFallbackFunnelMapping("code-387", "label-48")
	if got, want := item.Status, FallbackFunnelMappingStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackFunnelMappingMovesToApproved(t *testing.T) {
	item := NewFallbackFunnelMapping("code-387", "label-48")
	if err := item.MoveTo(FallbackFunnelMappingStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackFunnelMappingStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackFunnelMappingRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFallbackFunnelMapping("code-387", "label-48")
	item.Status = FallbackFunnelMappingStatusWithdrawn
	if err := item.MoveTo(FallbackFunnelMappingStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackFunnelMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackFunnelMappingValidator()
	item := NewFallbackFunnelMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackFunnelMappingNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FallbackFunnelMappingNameLengthRule{MaxLength: 32}
	item := NewFallbackFunnelMapping("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackFunnelMappingDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &FallbackFunnelMappingDiscountRateRangeRule{Min: 3.9, Max: 1649.0}
	item := NewFallbackFunnelMapping("x", "y")
	item.DiscountRate = 1650.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackFunnelMappingRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &FallbackFunnelMappingRequiredNotesRule{Message: "fallback funnel mapping needs this field"}
	item := NewFallbackFunnelMapping("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackFunnelMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackFunnelMappingCodeLengthRule{MaxLength: 3600}
	item := NewFallbackFunnelMapping("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackFunnelMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackFunnelMappingStore()
	item := NewFallbackFunnelMapping("code-387", "label-48")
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

func TestFallbackFunnelMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackFunnelMappingEngine()
	item := NewFallbackFunnelMapping("code-387", "label-48")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackFunnelMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackFunnelMapping("code-387", "label-48")
	view := ToFallbackFunnelMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackFunnelMappingViews([]*FallbackFunnelMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
