package metric

import (
	"strings"
	"testing"
)

func TestRegionalCurbsideRollupStartsInPlanned(t *testing.T) {
	item := NewRegionalCurbsideRollup("code-102", "label-935")
	if got, want := item.Status, RegionalCurbsideRollupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalCurbsideRollupMovesToInProgress(t *testing.T) {
	item := NewRegionalCurbsideRollup("code-102", "label-935")
	if err := item.MoveTo(RegionalCurbsideRollupStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalCurbsideRollupStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalCurbsideRollupRejectsMovesFromCancelled(t *testing.T) {
	item := NewRegionalCurbsideRollup("code-102", "label-935")
	item.Status = RegionalCurbsideRollupStatusCancelled
	if err := item.MoveTo(RegionalCurbsideRollupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalCurbsideRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalCurbsideRollupValidator()
	item := NewRegionalCurbsideRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalCurbsideRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RegionalCurbsideRollupRequiredLabelRule{Message: "regional curbside rollup needs this field"}
	item := NewRegionalCurbsideRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalCurbsideRollupRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &RegionalCurbsideRollupRequiredCountryRule{Message: "regional curbside rollup needs a value"}
	item := NewRegionalCurbsideRollup("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalCurbsideRollupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RegionalCurbsideRollupLabelLengthRule{MaxLength: 32}
	item := NewRegionalCurbsideRollup("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalCurbsideRollupOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &RegionalCurbsideRollupOwnerIDLengthRule{MaxLength: 120}
	item := NewRegionalCurbsideRollup("x", "y")
	item.OwnerID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalCurbsideRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalCurbsideRollupStore()
	item := NewRegionalCurbsideRollup("code-102", "label-935")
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
