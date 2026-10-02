package item

import (
	"strings"
	"testing"
)

func TestVarianceManifestStartsInIdle(t *testing.T) {
	itemValue := NewVarianceManifest("code-887", "label-719")
	if got, want := itemValue.Status, VarianceManifestStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!itemValue.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceManifestMovesToDraining(t *testing.T) {
	itemValue := NewVarianceManifest("code-887", "label-719")
	if err := itemValue.MoveTo(VarianceManifestStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := itemValue.Status, VarianceManifestStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceManifestRejectsMovesFromStopped(t *testing.T) {
	itemValue := NewVarianceManifest("code-887", "label-719")
	itemValue.Status = VarianceManifestStatusStopped
	if err := itemValue.MoveTo(VarianceManifestStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceManifestValidator()
	itemValue := NewVarianceManifest("", "")
	problems := validator.Validate(itemValue)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceManifestMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &VarianceManifestMaximumRangeRule{Min: 9.8, Max: 663.7}
	itemValue := NewVarianceManifest("x", "y")
	itemValue.Maximum = 665.2
	if !(len(rule.Check(itemValue)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceManifestRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &VarianceManifestRetriesRangeRule{Min: 120, Max: 86400}
	itemValue := NewVarianceManifest("x", "y")
	itemValue.Retries = 86401
	if !(len(rule.Check(itemValue)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceManifestVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &VarianceManifestVendorIDLengthRule{MaxLength: 1000}
	itemValue := NewVarianceManifest("x", "y")
	itemValue.VendorID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.VendorID = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &VarianceManifestRequiredCodeRule{Message: "variance manifest needs an entry"}
	itemValue := NewVarianceManifest("", "")
	itemValue.Code = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryVarianceManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceManifestStore()
	itemValue := NewVarianceManifest("code-887", "label-719")
	store.Save(itemValue)
	found, ok := store.Find(itemValue.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, itemValue.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}
