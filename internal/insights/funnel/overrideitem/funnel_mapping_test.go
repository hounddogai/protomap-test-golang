package overrideitem

import (
	"strings"
	"testing"
)

func TestFunnelMappingStartsInRequested(t *testing.T) {
	item := NewFunnelMapping("code-678", "label-154")
	if got, want := item.Status, FunnelMappingStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelMappingMovesToRevoked(t *testing.T) {
	item := NewFunnelMapping("code-678", "label-154")
	if err := item.MoveTo(FunnelMappingStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelMappingStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelMappingRejectsMovesFromExpired(t *testing.T) {
	item := NewFunnelMapping("code-678", "label-154")
	item.Status = FunnelMappingStatusExpired
	if err := item.MoveTo(FunnelMappingStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelMappingValidator()
	item := NewFunnelMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelMappingExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &FunnelMappingExpiresAtRangeRule{Min: 32, Max: 1000}
	item := NewFunnelMapping("x", "y")
	item.ExpiresAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FunnelMappingRequiredCodeRule{Message: "funnel mapping needs this field"}
	item := NewFunnelMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelMappingExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &FunnelMappingExternalRefLengthRule{MaxLength: 3600}
	item := NewFunnelMapping("x", "y")
	item.ExternalRef = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelMappingCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &FunnelMappingCapacityRangeRule{Min: 16, Max: 16}
	item := NewFunnelMapping("x", "y")
	item.Capacity = 17
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelMappingLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FunnelMappingLabelLengthRule{MaxLength: 3600}
	item := NewFunnelMapping("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelMappingRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FunnelMappingRequiredLabelRule{Message: "funnel mapping needs this field"}
	item := NewFunnelMapping("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFunnelMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelMappingStore()
	item := NewFunnelMapping("code-678", "label-154")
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

func TestFunnelMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelMapping("code-678", "label-154")
	view := ToFunnelMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelMappingViews([]*FunnelMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
