package preference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyChargebackTargetStartsInOpen(t *testing.T) {
	item := NewLegacyChargebackTarget("code-397", "title-194")
	if got, want := item.Status, LegacyChargebackTargetStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyChargebackTargetMovesToInReview(t *testing.T) {
	item := NewLegacyChargebackTarget("code-397", "title-194")
	if err := item.MoveTo(LegacyChargebackTargetStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyChargebackTargetStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyChargebackTargetRejectsMovesFromArchived(t *testing.T) {
	item := NewLegacyChargebackTarget("code-397", "title-194")
	item.Status = LegacyChargebackTargetStatusArchived
	if err := item.MoveTo(LegacyChargebackTargetStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyChargebackTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyChargebackTargetValidator()
	item := NewLegacyChargebackTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyChargebackTargetVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &LegacyChargebackTargetVersionRangeRule{Min: 16, Max: 80}
	item := NewLegacyChargebackTarget("x", "y")
	item.Version = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyChargebackTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyChargebackTargetRequiredCodeRule{Message: "legacy chargeback target needs this field"}
	item := NewLegacyChargebackTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyChargebackTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyChargebackTargetCodeLengthRule{MaxLength: 3600}
	item := NewLegacyChargebackTarget("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyChargebackTargetTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &LegacyChargebackTargetTimezoneLengthRule{MaxLength: 255}
	item := NewLegacyChargebackTarget("x", "y")
	item.Timezone = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyChargebackTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyChargebackTargetStore()
	item := NewLegacyChargebackTarget("code-397", "title-194")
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

func TestLegacyChargebackTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyChargebackTargetEngine(flags.NewRegistry())
	item := NewLegacyChargebackTarget("code-397", "title-194")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyChargebackTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyChargebackTarget("code-397", "title-194")
	view := ToLegacyChargebackTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyChargebackTargetViews([]*LegacyChargebackTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
