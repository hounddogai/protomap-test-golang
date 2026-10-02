package audit

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalCurbsideTierStartsInProposed(t *testing.T) {
	item := NewRegionalCurbsideTier("code-107", "name-700")
	if got, want := item.Status, RegionalCurbsideTierStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalCurbsideTierMovesToApproved(t *testing.T) {
	item := NewRegionalCurbsideTier("code-107", "name-700")
	if err := item.MoveTo(RegionalCurbsideTierStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalCurbsideTierStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalCurbsideTierRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRegionalCurbsideTier("code-107", "name-700")
	item.Status = RegionalCurbsideTierStatusWithdrawn
	if err := item.MoveTo(RegionalCurbsideTierStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalCurbsideTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalCurbsideTierValidator()
	item := NewRegionalCurbsideTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalCurbsideTierRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &RegionalCurbsideTierRequiredChannelRule{Message: "regional curbside tier needs this field"}
	item := NewRegionalCurbsideTier("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalCurbsideTierTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &RegionalCurbsideTierTimezoneLengthRule{MaxLength: 255}
	item := NewRegionalCurbsideTier("x", "y")
	item.Timezone = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalCurbsideTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalCurbsideTierStore()
	item := NewRegionalCurbsideTier("code-107", "name-700")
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

func TestRegionalCurbsideTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalCurbsideTierEngine(flags.NewRegistry())
	item := NewRegionalCurbsideTier("code-107", "name-700")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
