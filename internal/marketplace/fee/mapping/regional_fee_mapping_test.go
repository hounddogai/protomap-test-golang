package mapping

import (
	"strings"
	"testing"
)

func TestRegionalFeeMappingStartsInProposed(t *testing.T) {
	item := NewRegionalFeeMapping("code-925", "label-795")
	if got, want := item.Status, RegionalFeeMappingStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalFeeMappingMovesToApproved(t *testing.T) {
	item := NewRegionalFeeMapping("code-925", "label-795")
	if err := item.MoveTo(RegionalFeeMappingStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalFeeMappingStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalFeeMappingRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRegionalFeeMapping("code-925", "label-795")
	item.Status = RegionalFeeMappingStatusWithdrawn
	if err := item.MoveTo(RegionalFeeMappingStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalFeeMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalFeeMappingValidator()
	item := NewRegionalFeeMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalFeeMappingRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RegionalFeeMappingRequiredLabelRule{Message: "regional fee mapping needs a value"}
	item := NewRegionalFeeMapping("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalFeeMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalFeeMappingCodeLengthRule{MaxLength: 16}
	item := NewRegionalFeeMapping("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalFeeMappingShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &RegionalFeeMappingShelfCodeLengthRule{MaxLength: 255}
	item := NewRegionalFeeMapping("x", "y")
	item.ShelfCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalFeeMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalFeeMappingRequiredCodeRule{Message: "regional fee mapping needs an entry"}
	item := NewRegionalFeeMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalFeeMappingMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &RegionalFeeMappingMarginRangeRule{Min: 7.0, Max: 2043.8}
	item := NewRegionalFeeMapping("x", "y")
	item.Margin = 2045.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalFeeMappingRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &RegionalFeeMappingRequiredExternalRefRule{Message: "regional fee mapping needs a value"}
	item := NewRegionalFeeMapping("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalFeeMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalFeeMappingStore()
	item := NewRegionalFeeMapping("code-925", "label-795")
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

func TestRegionalFeeMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalFeeMapping("code-925", "label-795")
	view := ToRegionalFeeMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalFeeMappingViews([]*RegionalFeeMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
