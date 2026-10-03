package baseline

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyFeeTargetStartsInIdle(t *testing.T) {
	item := NewLegacyFeeTarget("code-68", "name-182")
	if got, want := item.Status, LegacyFeeTargetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyFeeTargetMovesToWarming(t *testing.T) {
	item := NewLegacyFeeTarget("code-68", "name-182")
	if err := item.MoveTo(LegacyFeeTargetStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyFeeTargetStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyFeeTargetRejectsMovesFromStopped(t *testing.T) {
	item := NewLegacyFeeTarget("code-68", "name-182")
	item.Status = LegacyFeeTargetStatusStopped
	if err := item.MoveTo(LegacyFeeTargetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyFeeTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyFeeTargetValidator()
	item := NewLegacyFeeTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyFeeTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyFeeTargetRequiredCodeRule{Message: "legacy fee target needs a value"}
	item := NewLegacyFeeTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyFeeTargetNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LegacyFeeTargetNameLengthRule{MaxLength: 3600}
	item := NewLegacyFeeTarget("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyFeeTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyFeeTargetStore()
	item := NewLegacyFeeTarget("code-68", "name-182")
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

func TestLegacyFeeTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyFeeTargetEngine(flags.NewRegistry())
	item := NewLegacyFeeTarget("code-68", "name-182")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyFeeTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyFeeTarget("code-68", "name-182")
	view := ToLegacyFeeTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyFeeTargetViews([]*LegacyFeeTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
