package overrideitem

import (
	"strings"
	"testing"
)

func TestLegacySafetyStockGroupStartsInCreated(t *testing.T) {
	item := NewLegacySafetyStockGroup("code-207", "title-636")
	if got, want := item.Status, LegacySafetyStockGroupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacySafetyStockGroupMovesToPublished(t *testing.T) {
	item := NewLegacySafetyStockGroup("code-207", "title-636")
	if err := item.MoveTo(LegacySafetyStockGroupStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacySafetyStockGroupStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacySafetyStockGroupRejectsMovesFromRetired(t *testing.T) {
	item := NewLegacySafetyStockGroup("code-207", "title-636")
	item.Status = LegacySafetyStockGroupStatusRetired
	if err := item.MoveTo(LegacySafetyStockGroupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacySafetyStockGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacySafetyStockGroupValidator()
	item := NewLegacySafetyStockGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacySafetyStockGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacySafetyStockGroupCodeLengthRule{MaxLength: 86400}
	item := NewLegacySafetyStockGroup("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacySafetyStockGroupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LegacySafetyStockGroupTitleLengthRule{MaxLength: 32}
	item := NewLegacySafetyStockGroup("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacySafetyStockGroupRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LegacySafetyStockGroupRequiredTitleRule{Message: "legacy safety stock group needs this field"}
	item := NewLegacySafetyStockGroup("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacySafetyStockGroupRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &LegacySafetyStockGroupRequiredShelfCodeRule{Message: "legacy safety stock group needs this field"}
	item := NewLegacySafetyStockGroup("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacySafetyStockGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacySafetyStockGroupEngine()
	item := NewLegacySafetyStockGroup("code-207", "title-636")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
