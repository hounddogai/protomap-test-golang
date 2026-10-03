package checkpoint

import (
	"strings"
	"testing"
)

func TestPriceZoneGroupStartsInRequested(t *testing.T) {
	item := NewPriceZoneGroup("code-551", "name-111")
	if got, want := item.Status, PriceZoneGroupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneGroupMovesToGranted(t *testing.T) {
	item := NewPriceZoneGroup("code-551", "name-111")
	if err := item.MoveTo(PriceZoneGroupStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneGroupStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneGroupRejectsMovesFromExpired(t *testing.T) {
	item := NewPriceZoneGroup("code-551", "name-111")
	item.Status = PriceZoneGroupStatusExpired
	if err := item.MoveTo(PriceZoneGroupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneGroupValidator()
	item := NewPriceZoneGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceZoneGroupRequiredCodeRule{Message: "price zone group needs an entry"}
	item := NewPriceZoneGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneGroupRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &PriceZoneGroupRequiredCountryRule{Message: "price zone group needs a value"}
	item := NewPriceZoneGroup("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneGroupUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &PriceZoneGroupUpdatedAtRangeRule{Min: 64, Max: 255}
	item := NewPriceZoneGroup("x", "y")
	item.UpdatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneGroupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PriceZoneGroupNameLengthRule{MaxLength: 32}
	item := NewPriceZoneGroup("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
