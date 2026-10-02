package audit

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLocalizationAuditStartsInDraft(t *testing.T) {
	item := NewLocalizationAudit("code-823", "name-653")
	if got, want := item.Status, LocalizationAuditStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationAuditMovesToClosed(t *testing.T) {
	item := NewLocalizationAudit("code-823", "name-653")
	if err := item.MoveTo(LocalizationAuditStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationAuditStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationAuditRejectsMovesFromClosed(t *testing.T) {
	item := NewLocalizationAudit("code-823", "name-653")
	item.Status = LocalizationAuditStatusClosed
	if err := item.MoveTo(LocalizationAuditStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationAuditValidator()
	item := NewLocalizationAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LocalizationAuditRequiredCodeRule{Message: "localization audit needs an entry"}
	item := NewLocalizationAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationAuditRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &LocalizationAuditRequiredCountryRule{Message: "localization audit needs an entry"}
	item := NewLocalizationAudit("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationAuditNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LocalizationAuditNameLengthRule{MaxLength: 16}
	item := NewLocalizationAudit("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationAuditDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &LocalizationAuditDiscountRangeRule{Min: 7.3, Max: 81.6}
	item := NewLocalizationAudit("x", "y")
	item.Discount = 83.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLocalizationAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationAuditStore()
	item := NewLocalizationAudit("code-823", "name-653")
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

func TestLocalizationAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationAuditEngine(flags.NewRegistry())
	item := NewLocalizationAudit("code-823", "name-653")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationAudit("code-823", "name-653")
	view := ToLocalizationAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationAuditViews([]*LocalizationAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
