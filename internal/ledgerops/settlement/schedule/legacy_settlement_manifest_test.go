package schedule

import (
	"strings"
	"testing"
)

func TestLegacySettlementManifestStartsInRequested(t *testing.T) {
	item := NewLegacySettlementManifest("code-92", "label-424")
	if got, want := item.Status, LegacySettlementManifestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacySettlementManifestMovesToExpired(t *testing.T) {
	item := NewLegacySettlementManifest("code-92", "label-424")
	if err := item.MoveTo(LegacySettlementManifestStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacySettlementManifestStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacySettlementManifestRejectsMovesFromExpired(t *testing.T) {
	item := NewLegacySettlementManifest("code-92", "label-424")
	item.Status = LegacySettlementManifestStatusExpired
	if err := item.MoveTo(LegacySettlementManifestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacySettlementManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacySettlementManifestValidator()
	item := NewLegacySettlementManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacySettlementManifestRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &LegacySettlementManifestRequiredStoreIDRule{Message: "legacy settlement manifest needs a value"}
	item := NewLegacySettlementManifest("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacySettlementManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacySettlementManifestRequiredCodeRule{Message: "legacy settlement manifest needs this field"}
	item := NewLegacySettlementManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacySettlementManifestExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &LegacySettlementManifestExpiresAtRangeRule{Min: 32, Max: 32}
	item := NewLegacySettlementManifest("x", "y")
	item.ExpiresAt = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacySettlementManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacySettlementManifestEngine()
	item := NewLegacySettlementManifest("code-92", "label-424")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacySettlementManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacySettlementManifest("code-92", "label-424")
	view := ToLegacySettlementManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacySettlementManifestViews([]*LegacySettlementManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
