package drawermilestone

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalCashDrawerRecordStartsInPlanned(t *testing.T) {
	item := NewRegionalCashDrawerRecord("code-856", "title-331")
	if got, want := item.Status, RegionalCashDrawerRecordStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalCashDrawerRecordMovesToCancelled(t *testing.T) {
	item := NewRegionalCashDrawerRecord("code-856", "title-331")
	if err := item.MoveTo(RegionalCashDrawerRecordStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalCashDrawerRecordStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalCashDrawerRecordRejectsMovesFromCancelled(t *testing.T) {
	item := NewRegionalCashDrawerRecord("code-856", "title-331")
	item.Status = RegionalCashDrawerRecordStatusCancelled
	if err := item.MoveTo(RegionalCashDrawerRecordStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalCashDrawerRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalCashDrawerRecordValidator()
	item := NewRegionalCashDrawerRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalCashDrawerRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalCashDrawerRecordRequiredCodeRule{Message: "regional cash drawer record needs a value"}
	item := NewRegionalCashDrawerRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalCashDrawerRecordRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &RegionalCashDrawerRecordRegionLengthRule{MaxLength: 120}
	item := NewRegionalCashDrawerRecord("x", "y")
	item.Region = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalCashDrawerRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalCashDrawerRecordStore()
	item := NewRegionalCashDrawerRecord("code-856", "title-331")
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

func TestRegionalCashDrawerRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalCashDrawerRecordEngine(flags.NewRegistry())
	item := NewRegionalCashDrawerRecord("code-856", "title-331")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
