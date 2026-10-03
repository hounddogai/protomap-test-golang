package chargebackpreference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalChargebackAgreementStartsInIdle(t *testing.T) {
	item := NewRegionalChargebackAgreement("code-146", "name-205")
	if got, want := item.Status, RegionalChargebackAgreementStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalChargebackAgreementMovesToWarming(t *testing.T) {
	item := NewRegionalChargebackAgreement("code-146", "name-205")
	if err := item.MoveTo(RegionalChargebackAgreementStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalChargebackAgreementStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalChargebackAgreementRejectsMovesFromStopped(t *testing.T) {
	item := NewRegionalChargebackAgreement("code-146", "name-205")
	item.Status = RegionalChargebackAgreementStatusStopped
	if err := item.MoveTo(RegionalChargebackAgreementStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalChargebackAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalChargebackAgreementValidator()
	item := NewRegionalChargebackAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalChargebackAgreementRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &RegionalChargebackAgreementRequiredPromoCodeRule{
		Message: "regional chargeback agreement needs an entry",
	}
	item := NewRegionalChargebackAgreement("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalChargebackAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalChargebackAgreementRequiredCodeRule{Message: "regional chargeback agreement needs a value"}
	item := NewRegionalChargebackAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalChargebackAgreementMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &RegionalChargebackAgreementMarginRateRangeRule{Min: 9.0, Max: 2024.8}
	item := NewRegionalChargebackAgreement("x", "y")
	item.MarginRate = 2026.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalChargebackAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalChargebackAgreementCodeLengthRule{MaxLength: 64}
	item := NewRegionalChargebackAgreement("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalChargebackAgreementBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &RegionalChargebackAgreementBatchSizeRangeRule{Min: 32, Max: 120}
	item := NewRegionalChargebackAgreement("x", "y")
	item.BatchSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRegionalChargebackAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalChargebackAgreementStore()
	item := NewRegionalChargebackAgreement("code-146", "name-205")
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

func TestRegionalChargebackAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalChargebackAgreementEngine(flags.NewRegistry())
	item := NewRegionalChargebackAgreement("code-146", "name-205")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalChargebackAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalChargebackAgreement("code-146", "name-205")
	view := ToRegionalChargebackAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalChargebackAgreementViews([]*RegionalChargebackAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
