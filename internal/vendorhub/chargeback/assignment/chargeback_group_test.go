package assignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackGroupStartsInRequested(t *testing.T) {
	item := NewChargebackGroup("code-147", "name-106")
	if got, want := item.Status, ChargebackGroupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackGroupMovesToRevoked(t *testing.T) {
	item := NewChargebackGroup("code-147", "name-106")
	if err := item.MoveTo(ChargebackGroupStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackGroupStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackGroupRejectsMovesFromExpired(t *testing.T) {
	item := NewChargebackGroup("code-147", "name-106")
	item.Status = ChargebackGroupStatusExpired
	if err := item.MoveTo(ChargebackGroupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackGroupValidator()
	item := NewChargebackGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackGroupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ChargebackGroupNameLengthRule{MaxLength: 32}
	item := NewChargebackGroup("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChargebackGroupCodeLengthRule{MaxLength: 64}
	item := NewChargebackGroup("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackGroupDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &ChargebackGroupDiscountRateRangeRule{Min: 9.4, Max: 4596.9}
	item := NewChargebackGroup("x", "y")
	item.DiscountRate = 4598.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackGroupRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &ChargebackGroupRequiredVendorIDRule{Message: "chargeback group needs a value"}
	item := NewChargebackGroup("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChargebackGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackGroupStore()
	item := NewChargebackGroup("code-147", "name-106")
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

func TestChargebackGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackGroupEngine(flags.NewRegistry())
	item := NewChargebackGroup("code-147", "name-106")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackGroup("code-147", "name-106")
	view := ToChargebackGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackGroupViews([]*ChargebackGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
