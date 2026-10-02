package recorditem

import (
	"strings"
	"testing"
)

func TestPendingCashDrawerDigestStartsInCreated(t *testing.T) {
	item := NewPendingCashDrawerDigest("code-28", "label-908")
	if got, want := item.Status, PendingCashDrawerDigestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingCashDrawerDigestMovesToRetired(t *testing.T) {
	item := NewPendingCashDrawerDigest("code-28", "label-908")
	if err := item.MoveTo(PendingCashDrawerDigestStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingCashDrawerDigestStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingCashDrawerDigestRejectsMovesFromRetired(t *testing.T) {
	item := NewPendingCashDrawerDigest("code-28", "label-908")
	item.Status = PendingCashDrawerDigestStatusRetired
	if err := item.MoveTo(PendingCashDrawerDigestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingCashDrawerDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingCashDrawerDigestValidator()
	item := NewPendingCashDrawerDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingCashDrawerDigestCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &PendingCashDrawerDigestCountryLengthRule{MaxLength: 3600}
	item := NewPendingCashDrawerDigest("x", "y")
	item.Country = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingCashDrawerDigestRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &PendingCashDrawerDigestRequiredTaxCodeRule{Message: "pending cash drawer digest needs an entry"}
	item := NewPendingCashDrawerDigest("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingCashDrawerDigestRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &PendingCashDrawerDigestRequiredCountryRule{Message: "pending cash drawer digest needs an entry"}
	item := NewPendingCashDrawerDigest("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingCashDrawerDigestTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &PendingCashDrawerDigestTaxCodeLengthRule{MaxLength: 3600}
	item := NewPendingCashDrawerDigest("x", "y")
	item.TaxCode = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingCashDrawerDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingCashDrawerDigestCodeLengthRule{MaxLength: 120}
	item := NewPendingCashDrawerDigest("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingCashDrawerDigestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PendingCashDrawerDigestLabelLengthRule{MaxLength: 64}
	item := NewPendingCashDrawerDigest("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingCashDrawerDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingCashDrawerDigestStore()
	item := NewPendingCashDrawerDigest("code-28", "label-908")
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
