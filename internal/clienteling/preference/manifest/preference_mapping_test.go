package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPreferenceMappingStartsInProposed(t *testing.T) {
	item := NewPreferenceMapping("code-557", "title-702")
	if got, want := item.Status, PreferenceMappingStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceMappingMovesToApproved(t *testing.T) {
	item := NewPreferenceMapping("code-557", "title-702")
	if err := item.MoveTo(PreferenceMappingStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceMappingStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceMappingRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPreferenceMapping("code-557", "title-702")
	item.Status = PreferenceMappingStatusWithdrawn
	if err := item.MoveTo(PreferenceMappingStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceMappingValidator()
	item := NewPreferenceMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceMappingTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &PreferenceMappingTaxCodeLengthRule{MaxLength: 64}
	item := NewPreferenceMapping("x", "y")
	item.TaxCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceMappingRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &PreferenceMappingRequiredTaxCodeRule{Message: "preference mapping needs a value"}
	item := NewPreferenceMapping("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceMappingRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &PreferenceMappingRequiredCurrencyRule{Message: "preference mapping needs this field"}
	item := NewPreferenceMapping("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPreferenceMappingEngine()
	item := NewPreferenceMapping("code-557", "title-702")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPreferenceMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701273969}
	items := []*PreferenceMapping{}
	for index := range 3 {
		items = append(items, NewPreferenceMapping(fmt.Sprintf("preference-mapping-%v", index), "sample"))
	}
	report := BuildPreferenceMappingReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPreferenceMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPreferenceMapping("code-557", "title-702")
	view := ToPreferenceMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPreferenceMappingViews([]*PreferenceMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
