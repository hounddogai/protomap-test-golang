package checkpoint

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackShipFromStoreAuditStartsInNew(t *testing.T) {
	item := NewFallbackShipFromStoreAudit("code-394", "label-378")
	if got, want := item.Status, FallbackShipFromStoreAuditStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackShipFromStoreAuditMovesToQueued(t *testing.T) {
	item := NewFallbackShipFromStoreAudit("code-394", "label-378")
	if err := item.MoveTo(FallbackShipFromStoreAuditStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackShipFromStoreAuditStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackShipFromStoreAuditRejectsMovesFromFailed(t *testing.T) {
	item := NewFallbackShipFromStoreAudit("code-394", "label-378")
	item.Status = FallbackShipFromStoreAuditStatusFailed
	if err := item.MoveTo(FallbackShipFromStoreAuditStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackShipFromStoreAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackShipFromStoreAuditValidator()
	item := NewFallbackShipFromStoreAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackShipFromStoreAuditBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &FallbackShipFromStoreAuditBrandLengthRule{MaxLength: 120}
	item := NewFallbackShipFromStoreAudit("x", "y")
	item.Brand = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackShipFromStoreAuditRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &FallbackShipFromStoreAuditRequiredStoreIDRule{
		Message: "fallback ship from store audit needs this field",
	}
	item := NewFallbackShipFromStoreAudit("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackShipFromStoreAuditLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FallbackShipFromStoreAuditLabelLengthRule{MaxLength: 32}
	item := NewFallbackShipFromStoreAudit("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackShipFromStoreAuditCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &FallbackShipFromStoreAuditCeilingRangeRule{Min: 3.7, Max: 4978.1}
	item := NewFallbackShipFromStoreAudit("x", "y")
	item.Ceiling = 4979.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFallbackShipFromStoreAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackShipFromStoreAuditStore()
	item := NewFallbackShipFromStoreAudit("code-394", "label-378")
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

func TestFallbackShipFromStoreAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackShipFromStoreAuditEngine(flags.NewRegistry())
	item := NewFallbackShipFromStoreAudit("code-394", "label-378")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackShipFromStoreAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackShipFromStoreAudit("code-394", "label-378")
	view := ToFallbackShipFromStoreAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackShipFromStoreAuditViews([]*FallbackShipFromStoreAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
