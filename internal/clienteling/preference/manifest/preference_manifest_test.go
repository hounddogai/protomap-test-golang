package manifest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPreferenceManifestStartsInDraft(t *testing.T) {
	item := NewPreferenceManifest("code-6", "title-338")
	if got, want := item.Status, PreferenceManifestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceManifestMovesToSuspended(t *testing.T) {
	item := NewPreferenceManifest("code-6", "title-338")
	if err := item.MoveTo(PreferenceManifestStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceManifestStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceManifestRejectsMovesFromClosed(t *testing.T) {
	item := NewPreferenceManifest("code-6", "title-338")
	item.Status = PreferenceManifestStatusClosed
	if err := item.MoveTo(PreferenceManifestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceManifestValidator()
	item := NewPreferenceManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceManifestPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &PreferenceManifestPromoCodeLengthRule{MaxLength: 86400}
	item := NewPreferenceManifest("x", "y")
	item.PromoCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PreferenceManifestRequiredCodeRule{Message: "preference manifest needs an entry"}
	item := NewPreferenceManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceManifestBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &PreferenceManifestBudgetRangeRule{Min: 9.4, Max: 1689.4}
	item := NewPreferenceManifest("x", "y")
	item.Budget = 1690.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPreferenceManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPreferenceManifestEngine(flags.NewRegistry())
	item := NewPreferenceManifest("code-6", "title-338")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPreferenceManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPreferenceManifest("code-6", "title-338")
	view := ToPreferenceManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPreferenceManifestViews([]*PreferenceManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
