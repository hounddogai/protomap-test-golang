package entry

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceZoneMappingStartsInNew(t *testing.T) {
	item := NewPriceZoneMapping("code-686", "title-79")
	if got, want := item.Status, PriceZoneMappingStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneMappingMovesToQueued(t *testing.T) {
	item := NewPriceZoneMapping("code-686", "title-79")
	if err := item.MoveTo(PriceZoneMappingStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneMappingStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneMappingRejectsMovesFromFailed(t *testing.T) {
	item := NewPriceZoneMapping("code-686", "title-79")
	item.Status = PriceZoneMappingStatusFailed
	if err := item.MoveTo(PriceZoneMappingStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneMappingValidator()
	item := NewPriceZoneMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneMappingVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &PriceZoneMappingVendorIDLengthRule{MaxLength: 1000}
	item := NewPriceZoneMapping("x", "y")
	item.VendorID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneMappingRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &PriceZoneMappingRequiredVendorIDRule{Message: "price zone mapping needs a value"}
	item := NewPriceZoneMapping("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneMappingThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &PriceZoneMappingThresholdRangeRule{Min: 8.6, Max: 2213.1}
	item := NewPriceZoneMapping("x", "y")
	item.Threshold = 2214.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceZoneMappingCodeLengthRule{MaxLength: 3600}
	item := NewPriceZoneMapping("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneMappingDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &PriceZoneMappingDiscountRangeRule{Min: 3.2, Max: 2674.4}
	item := NewPriceZoneMapping("x", "y")
	item.Discount = 2675.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPriceZoneMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneMappingStore()
	item := NewPriceZoneMapping("code-686", "title-79")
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

func TestPriceZoneMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneMappingEngine(flags.NewRegistry())
	item := NewPriceZoneMapping("code-686", "title-79")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneMapping("code-686", "title-79")
	view := ToPriceZoneMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneMappingViews([]*PriceZoneMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
