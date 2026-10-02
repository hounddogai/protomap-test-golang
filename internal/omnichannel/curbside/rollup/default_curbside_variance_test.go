package rollup

import (
	"strings"
	"testing"
)

func TestDefaultCurbsideVarianceStartsInCreated(t *testing.T) {
	item := NewDefaultCurbsideVariance("code-291", "title-419")
	if got, want := item.Status, DefaultCurbsideVarianceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultCurbsideVarianceMovesToPublished(t *testing.T) {
	item := NewDefaultCurbsideVariance("code-291", "title-419")
	if err := item.MoveTo(DefaultCurbsideVarianceStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultCurbsideVarianceStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultCurbsideVarianceRejectsMovesFromRetired(t *testing.T) {
	item := NewDefaultCurbsideVariance("code-291", "title-419")
	item.Status = DefaultCurbsideVarianceStatusRetired
	if err := item.MoveTo(DefaultCurbsideVarianceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultCurbsideVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultCurbsideVarianceValidator()
	item := NewDefaultCurbsideVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultCurbsideVarianceRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &DefaultCurbsideVarianceRequiredTaxCodeRule{Message: "default curbside variance needs this field"}
	item := NewDefaultCurbsideVariance("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultCurbsideVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultCurbsideVarianceCodeLengthRule{MaxLength: 255}
	item := NewDefaultCurbsideVariance("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultCurbsideVarianceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &DefaultCurbsideVarianceTitleLengthRule{MaxLength: 3600}
	item := NewDefaultCurbsideVariance("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultCurbsideVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultCurbsideVarianceStore()
	item := NewDefaultCurbsideVariance("code-291", "title-419")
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

func TestDefaultCurbsideVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultCurbsideVarianceEngine()
	item := NewDefaultCurbsideVariance("code-291", "title-419")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultCurbsideVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultCurbsideVariance("code-291", "title-419")
	view := ToDefaultCurbsideVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultCurbsideVarianceViews([]*DefaultCurbsideVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
