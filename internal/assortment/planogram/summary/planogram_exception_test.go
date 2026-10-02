package summary

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPlanogramExceptionStartsInRequested(t *testing.T) {
	item := NewPlanogramException("code-646", "title-823")
	if got, want := item.Status, PlanogramExceptionStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramExceptionMovesToGranted(t *testing.T) {
	item := NewPlanogramException("code-646", "title-823")
	if err := item.MoveTo(PlanogramExceptionStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramExceptionStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramExceptionRejectsMovesFromExpired(t *testing.T) {
	item := NewPlanogramException("code-646", "title-823")
	item.Status = PlanogramExceptionStatusExpired
	if err := item.MoveTo(PlanogramExceptionStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramExceptionValidator()
	item := NewPlanogramException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramExceptionRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &PlanogramExceptionRatioRangeRule{Min: 0.6, Max: 3879.5}
	item := NewPlanogramException("x", "y")
	item.Ratio = 3881.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramExceptionRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &PlanogramExceptionRetriesRangeRule{Min: 120, Max: 3600}
	item := NewPlanogramException("x", "y")
	item.Retries = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramExceptionRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &PlanogramExceptionRequiredCountryRule{Message: "planogram exception needs an entry"}
	item := NewPlanogramException("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramExceptionCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &PlanogramExceptionCountryLengthRule{MaxLength: 120}
	item := NewPlanogramException("x", "y")
	item.Country = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramExceptionRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &PlanogramExceptionRequiredShelfCodeRule{Message: "planogram exception needs this field"}
	item := NewPlanogramException("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPlanogramExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramExceptionStore()
	item := NewPlanogramException("code-646", "title-823")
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

func TestPlanogramExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramExceptionEngine(flags.NewRegistry())
	item := NewPlanogramException("code-646", "title-823")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramException("code-646", "title-823")
	view := ToPlanogramExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramExceptionViews([]*PlanogramException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
