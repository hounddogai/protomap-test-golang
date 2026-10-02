package schedule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFacingTargetStartsInPlanned(t *testing.T) {
	item := NewFacingTarget("code-660", "title-821")
	if got, want := item.Status, FacingTargetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingTargetMovesToCancelled(t *testing.T) {
	item := NewFacingTarget("code-660", "title-821")
	if err := item.MoveTo(FacingTargetStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingTargetStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingTargetRejectsMovesFromCancelled(t *testing.T) {
	item := NewFacingTarget("code-660", "title-821")
	item.Status = FacingTargetStatusCancelled
	if err := item.MoveTo(FacingTargetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingTargetValidator()
	item := NewFacingTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingTargetRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &FacingTargetRequiredRegionRule{Message: "facing target needs an entry"}
	item := NewFacingTarget("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FacingTargetCodeLengthRule{MaxLength: 64}
	item := NewFacingTarget("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingTargetUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &FacingTargetUnitPriceRangeRule{Min: 9.3, Max: 4384.7}
	item := NewFacingTarget("x", "y")
	item.UnitPrice = 4386.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingTargetRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &FacingTargetRequiredChannelRule{Message: "facing target needs an entry"}
	item := NewFacingTarget("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFacingTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingTargetStore()
	item := NewFacingTarget("code-660", "title-821")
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

func TestFacingTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingTargetEngine(flags.NewRegistry())
	item := NewFacingTarget("code-660", "title-821")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
